package services

import (
	"bytes"
	"context"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net"
	"net/url"
	"strings"
	"time"
)

// StartMQTTSubscriber runs an optional pure-Go MQTT 3.1.1 subscriber loop when MQTT_BROKER_URL
// is configured (e.g. "tcp://127.0.0.1:1883"), piping IoT telemetry frames straight into SensorIngestionService.
func StartMQTTSubscriber(ctx context.Context, brokerURL, topicPrefix string, ing *SensorIngestionService) {
	if strings.TrimSpace(brokerURL) == "" || ing == nil || ing.Pool == nil {
		return
	}
	if strings.TrimSpace(topicPrefix) == "" {
		topicPrefix = "verdant/farms"
	}
	topicFilter := strings.TrimRight(topicPrefix, "/") + "/+/fields/+/sensors/+/telemetry"

	go func() {
		for {
			if ctx.Err() != nil {
				return
			}
			if err := runMQTTSession(ctx, brokerURL, topicFilter, ing); err != nil && ctx.Err() == nil {
				log.Printf("mqtt subscriber reconnecting (%s): %v", brokerURL, err)
			}
			select {
			case <-ctx.Done():
				return
			case <-time.After(10 * time.Second):
			}
		}
	}()
}

func runMQTTSession(ctx context.Context, brokerURL, topicFilter string, ing *SensorIngestionService) error {
	addr := brokerURL
	if u, err := url.Parse(brokerURL); err == nil && u.Host != "" {
		addr = u.Host
	}
	conn, err := (&net.Dialer{Timeout: 5 * time.Second}).DialContext(ctx, "tcp", addr)
	if err != nil {
		return err
	}
	defer conn.Close()

	// Send MQTT 3.1.1 CONNECT packet
	clientID := "verdant-api-" + newUUIDStr()[:8]
	var connectPayload bytes.Buffer
	writeMQTTStr(&connectPayload, "MQTT")
	connectPayload.WriteByte(4) // Protocol level 4 (3.1.1)
	connectPayload.WriteByte(0x02) // Clean session
	_ = binary.Write(&connectPayload, binary.BigEndian, uint16(60))
	writeMQTTStr(&connectPayload, clientID)

	if err := writeMQTTPacket(conn, 0x10, connectPayload.Bytes()); err != nil {
		return err
	}
	if pktType, _, err := readMQTTPacket(conn); err != nil || pktType != 2 {
		return fmt.Errorf("mqtt connack failed: pkt=%d err=%v", pktType, err)
	}

	// Send SUBSCRIBE packet (QoS 0)
	var subPayload bytes.Buffer
	_ = binary.Write(&subPayload, binary.BigEndian, uint16(1)) // Packet Identifier
	writeMQTTStr(&subPayload, topicFilter)
	subPayload.WriteByte(0)
	if err := writeMQTTPacket(conn, 0x82, subPayload.Bytes()); err != nil {
		return err
	}

	log.Printf("mqtt subscriber connected to %s on topic %s", addr, topicFilter)
	go func() {
		ticker := time.NewTicker(30 * time.Second)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				_ = writeMQTTPacket(conn, 0xC0, nil) // PINGREQ
			}
		}
	}()

	for {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		_ = conn.SetReadDeadline(time.Now().Add(75 * time.Second))
		pktType, payload, err := readMQTTPacket(conn)
		if err != nil {
			return err
		}
		if pktType == 3 { // PUBLISH
			topic, msgBody, ok := decodeMQTTPublish(payload)
			if !ok {
				continue
			}
			_ = handleMQTTPublish(ctx, ing, topic, msgBody)
		}
	}
}

func handleMQTTPublish(ctx context.Context, ing *SensorIngestionService, topic string, payload []byte) error {
	farmID, fieldID, sensorIdent, err := ParseMQTTTopic(topic)
	if err != nil {
		return err
	}
	var in TelemetryInput
	if err := json.Unmarshal(payload, &in); err != nil {
		return err
	}
	in.FieldID = fieldID
	if in.FarmID == "" {
		in.FarmID = farmID
	}
	if in.SensorIdentifier == "" {
		in.SensorIdentifier = sensorIdent
	}
	in.IngestionSource = "mqtt"

	var ownerID string
	if err := ing.Pool.QueryRow(ctx, `SELECT user_id::text FROM fields WHERE id = $1`, fieldID).Scan(&ownerID); err != nil {
		return err
	}
	_, err = ing.IngestTelemetry(ctx, ownerID, in)
	return err
}

func writeMQTTStr(w *bytes.Buffer, s string) {
	_ = binary.Write(w, binary.BigEndian, uint16(len(s)))
	w.WriteString(s)
}

func writeMQTTPacket(w io.Writer, header byte, payload []byte) error {
	var buf bytes.Buffer
	buf.WriteByte(header)
	x := len(payload)
	for {
		enc := byte(x % 128)
		x /= 128
		if x > 0 {
			enc |= 0x80
		}
		buf.WriteByte(enc)
		if x == 0 {
			break
		}
	}
	buf.Write(payload)
	_, err := w.Write(buf.Bytes())
	return err
}

func readMQTTPacket(r io.Reader) (byte, []byte, error) {
	var hdr [1]byte
	if _, err := io.ReadFull(r, hdr[:]); err != nil {
		return 0, nil, err
	}
	pktType := hdr[0] >> 4
	mult := 1
	remLen := 0
	for {
		var b [1]byte
		if _, err := io.ReadFull(r, b[:]); err != nil {
			return 0, nil, err
		}
		remLen += int(b[0]&127) * mult
		mult *= 128
		if (b[0] & 128) == 0 {
			break
		}
		if mult > 128*128*128 {
			return 0, nil, errors.New("malformed mqtt length")
		}
	}
	payload := make([]byte, remLen)
	if _, err := io.ReadFull(r, payload); err != nil {
		return 0, nil, err
	}
	return pktType, payload, nil
}

func decodeMQTTPublish(payload []byte) (string, []byte, bool) {
	if len(payload) < 2 {
		return "", nil, false
	}
	tLen := int(binary.BigEndian.Uint16(payload[0:2]))
	if 2+tLen > len(payload) {
		return "", nil, false
	}
	return string(payload[2 : 2+tLen]), payload[2+tLen:], true
}
