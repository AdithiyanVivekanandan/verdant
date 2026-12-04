from app.core.database import Base  # noqa: F401
from app.models.base import Profile, Field, Sensor, SensorReading, WeatherRecord, Alert  # noqa: F401
from app.models.irrigation import (  # noqa: F401
    IrrigationEvent,
    IrrigationSchedule,
    IrrigationPrediction,
    FieldIrrigationSettings,
    FarmerIrrigationPreference,
)
from app.models.platform import (  # noqa: F401
    FarmerBriefPreference,
    FarmTimelineEvent,
    KnowledgeSource,
    KnowledgeRecord,
    Conversation,
    Message,
    FarmerMemory,
    FarmTask,
    ToolConfirmation,
    AIAuditLog,
    SoilAnalysis,
    CropCycle,
    VisionDiagnosis,
    SensorReadingRaw,
    WeatherForecastSnapshot,
    FarmerFeedbackOutcome,
    ModelOpsAudit,
    DecisionSnapshot,
    TelemetrySyncOutbox,
)