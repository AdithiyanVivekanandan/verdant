#![no_std]
#![allow(static_mut_refs)]

use core::panic::PanicInfo;

#[panic_handler]
fn panic(_info: &PanicInfo) -> ! {
    loop {}
}

const MAX_COLS: usize = 28;
const MAX_ROWS: usize = 10;
const MAX_VERTS: usize = MAX_COLS * MAX_ROWS;
const MAX_DROPS: usize = 48;

// Output buffers stored in linear WASM memory so JS reads zero-copy Float32Array views.
// [screen_x, screen_y, light_shade] per vertex
static mut VERT_BUF: [f32; MAX_VERTS * 3] = [0.0; MAX_VERTS * 3];
// [x, y, len, alpha] per raindrop
static mut DROP_BUF: [f32; MAX_DROPS * 4] = [0.0; MAX_DROPS * 4];

const PI: f32 = 3.14159265;
const TWO_PI: f32 = 6.2831853;

#[inline]
fn wrap_angle(mut x: f32) -> f32 {
    while x > PI {
        x -= TWO_PI;
    }
    while x < -PI {
        x += TWO_PI;
    }
    x
}

#[inline]
fn fast_sin(x: f32) -> f32 {
    let x = wrap_angle(x);
    let x2 = x * x;
    x * (1.0 - x2 * (0.16666667 - x2 * (0.00833333 - x2 * 0.0001984)))
}

#[inline]
fn fast_cos(x: f32) -> f32 {
    fast_sin(x + 1.5707963)
}

#[inline]
fn clamp_f(v: f32, lo: f32, hi: f32) -> f32 {
    if v < lo {
        lo
    } else if v > hi {
        hi
    } else {
        v
    }
}

#[no_mangle]
pub extern "C" fn ptr_vertices() -> *const f32 {
    unsafe { VERT_BUF.as_ptr() }
}

#[no_mangle]
pub extern "C" fn ptr_drops() -> *const f32 {
    unsafe { DROP_BUF.as_ptr() }
}

/// Computes a 3D perspective terraced hillside & irrigation ripple grid in-place inside WASM memory.
#[no_mangle]
pub extern "C" fn compute_terrain(
    width: f32,
    height: f32,
    time_s: f32,
    moisture_norm: f32,
    rain_mm: f32,
    tilt_x: f32,
    tilt_y: f32,
    cols_in: i32,
    rows_in: i32,
) -> i32 {
    let cols = if cols_in < 4 {
        4
    } else if cols_in as usize > MAX_COLS {
        MAX_COLS
    } else {
        cols_in as usize
    };
    let rows = if rows_in < 3 {
        3
    } else if rows_in as usize > MAX_ROWS {
        MAX_ROWS
    } else {
        rows_in as usize
    };

    let moisture = clamp_f(moisture_norm, 0.0, 1.0);
    let rain_boost = clamp_f(rain_mm * 0.08, 0.0, 1.0);
    let yaw = clamp_f(tilt_x, -0.45, 0.45);
    let pitch = 0.56 + clamp_f(tilt_y, -0.25, 0.25);
    let cy = fast_cos(yaw);
    let sy = fast_sin(yaw);
    let cp = fast_cos(pitch);
    let sp = fast_sin(pitch);

    let mut idx = 0usize;
    for r in 0..rows {
        let v = (r as f32) / ((rows - 1) as f32); // 0 far horizon -> 1 foreground
        for c in 0..cols {
            let u = (c as f32) / ((cols - 1) as f32) - 0.5; // -0.5 .. 0.5

            // 3D world space (x, y_height, z_depth)
            let wx = u * 2.55;
            let wz = (1.0 - v) * 2.15 + 0.55;

            // Layered agricultural terrace contour + crop wind shimmer + rain ripple
            let ridge = 0.24 * fast_sin(u * 3.8 + v * 1.4) + 0.12 * fast_cos(u * 7.2 - 0.6);
            let step_terrace = ((1.0 - v) * 5.0) * 0.14;
            let breeze = 0.018 * fast_sin(time_s * (1.25 + rain_boost * 1.5) + u * 6.0 + v * 3.5);
            let wy = ridge + step_terrace + breeze - 0.22;

            // Camera pitch + yaw rotation
            let rx = wx * cy - wz * sy;
            let rz = wx * sy + wz * cy;
            let py = wy * cp - rz * sp;
            let pz = wy * sp + rz * cp + 2.4;

            let inv_z = 1.65 / clamp_f(pz, 0.5, 6.0);
            let sx = width * 0.5 + rx * width * 0.54 * inv_z;
            let sy_proj = height * (0.64 - py * 0.62 * inv_z);

            // Normalized directional light factor for vertex fill
            let shade = clamp_f(0.45 + wy * 0.95 + moisture * 0.22 - v * 0.18, 0.08, 1.0);

            unsafe {
                VERT_BUF[idx] = sx;
                VERT_BUF[idx + 1] = sy_proj;
                VERT_BUF[idx + 2] = shade;
            }
            idx += 3;
        }
    }
    (cols * rows) as i32
}

/// Computes active parallax rain streak geometry scaled by live rainfall mm & wind speed.
#[no_mangle]
pub extern "C" fn compute_rain(
    width: f32,
    height: f32,
    time_s: f32,
    rain_mm: f32,
    wind_ms: f32,
) -> i32 {
    if rain_mm <= 0.05 || width <= 0.0 || height <= 0.0 {
        return 0;
    }
    let count = clamp_f(rain_mm * 5.0 + 10.0, 10.0, MAX_DROPS as f32) as usize;
    let wind_tilt = clamp_f(wind_ms * 1.8, -14.0, 14.0);
    let mut i = 0usize;
    while i < count {
        let fi = i as f32;
        // Deterministic quasi-random seed per drop index
        let hx = (fi * 17.13).sin_approx_hash();
        let depth = 0.45 + 0.55 * (fi * 7.31).fract_hash();
        let speed = (110.0 + rain_mm * 8.0) * depth;
        let phase = (time_s * speed + fi * 43.0) % (height + 36.0);
        let x_raw = hx * width + wind_tilt * (phase / (height + 1.0)) * 4.0;
        let x = ((x_raw % width) + width) % width;
        let y = phase - 24.0;
        let len = (9.0 + rain_mm * 0.6) * depth;
        let alpha = clamp_f(0.22 + depth * 0.36, 0.15, 0.65);

        let base = i * 4;
        unsafe {
            DROP_BUF[base] = x;
            DROP_BUF[base + 1] = y;
            DROP_BUF[base + 2] = len;
            DROP_BUF[base + 3] = alpha;
        }
        i += 1;
    }
    count as i32
}

trait TinyHash {
    fn fract_hash(self) -> f32;
    fn sin_approx_hash(self) -> f32;
}

impl TinyHash for f32 {
    #[inline]
    fn fract_hash(self) -> f32 {
        let s = fast_sin(self) * 4375.5453;
        let f = s - (s as i32) as f32;
        if f < 0.0 {
            f + 1.0
        } else {
            f
        }
    }
    #[inline]
    fn sin_approx_hash(self) -> f32 {
        (self * 0.61803399 + fast_sin(self) * 0.37).fract_hash()
    }
}
