"""Structured schemas and licensing validation for Verdant agricultural knowledge."""

from dataclasses import dataclass, field
from typing import Any, Dict, List, Optional

ALLOWED_DOMAINS = {
    "crop_encyclopedia",
    "crop_varieties",
    "crop_calendars",
    "soil_science",
    "soil_nutrient_management",
    "irrigation_science",
    "plant_pathology",
    "pest_management",
    "weed_management",
    "fertilizer_management",
    "organic_farming",
    "crop_protection",
    "agricultural_economics",
    "market_intelligence",
    "post_harvest_management",
    "regional_practices",
    "government_schemes",
    "agricultural_safety",
}

ALLOWED_LICENSES = {
    "FAO_OPEN",
    "ICAR_PUBLIC_EXTENSION",
    "TNAU_AGRITECH_ATTRIBUTION",
    "IMD_PUBLIC",
    "NASA_POWER_OPEN",
    "ISRIC_SOILGRIDS_CC_BY",
    "CABI_OPEN_ACCESS",
    "GOVT_INDIA_PUBLIC_PORTAL",
    "STATE_AG_UNIV_EXTENSION",
}

ALLOWED_QUALITY = {"peer_reviewed", "extension_manual", "government_advisory", "reference_table"}


@dataclass
class KnowledgeSource:
    source_org: str
    title: str
    license_status: str
    region: str
    url: str
    published_at: Optional[str] = None
    verified_at: Optional[str] = None
    active: bool = True

    def validate(self) -> None:
        if not self.source_org.strip() or not self.title.strip():
            raise ValueError("source_org and title are required")
        if self.license_status not in ALLOWED_LICENSES:
            raise ValueError(
                f"Rejected source '{self.title}': license '{self.license_status}' is not in verified allowlist"
            )
        if not (self.url.startswith("https://") or self.url.startswith("http://")):
            raise ValueError(f"Invalid source URL for '{self.title}': {self.url}")


@dataclass
class KnowledgeRecord:
    record_slug: str
    domain: str
    crop: str
    region: str
    source_org: str
    source_url: str
    source_title: str
    license_status: str
    variety: str = ""
    soil_type: str = ""
    climate: str = ""
    growth_stage: str = ""
    recommended_practices: List[str] = field(default_factory=list)
    limitations: List[str] = field(default_factory=list)
    supporting_evidence: str = ""
    publication_date: Optional[str] = None
    last_verified_at: Optional[str] = None
    confidence_quality: str = "extension_manual"
    version: int = 1
    extra: Dict[str, Any] = field(default_factory=dict)

    def validate(self) -> None:
        if not self.record_slug.strip():
            raise ValueError("record_slug is required")
        if self.domain not in ALLOWED_DOMAINS:
            raise ValueError(f"Unsupported domain '{self.domain}' in '{self.record_slug}'")
        if self.license_status not in ALLOWED_LICENSES:
            raise ValueError(
                f"Rejected record '{self.record_slug}': license '{self.license_status}' is not approved"
            )
        if self.confidence_quality not in ALLOWED_QUALITY:
            raise ValueError(
                f"Invalid confidence_quality '{self.confidence_quality}' in '{self.record_slug}'"
            )
        if not self.supporting_evidence.strip() and not self.recommended_practices:
            raise ValueError(f"Record '{self.record_slug}' must contain evidence or practices")
        if not (self.source_url.startswith("https://") or self.source_url.startswith("http://")):
            raise ValueError(f"Invalid source_url in '{self.record_slug}': {self.source_url}")
        if not self.last_verified_at:
            raise ValueError(f"Record '{self.record_slug}' requires last_verified_at date")

    def to_searchable_text(self) -> str:
        parts: List[str] = []
        head = f"{self.crop or 'General Agriculture'} | Domain: {self.domain} | Region: {self.region}"
        if self.growth_stage:
            head += f" | Stage: {self.growth_stage}"
        if self.soil_type:
            head += f" | Soil: {self.soil_type}"
        if self.variety:
            head += f" | Variety: {self.variety}"
        parts.append(head)
        if self.supporting_evidence:
            parts.append(self.supporting_evidence.strip())
        if self.recommended_practices:
            parts.append("Recommended practices: " + " ".join(p.strip() for p in self.recommended_practices))
        if self.limitations:
            parts.append("Limitations & cautions: " + " ".join(l.strip() for l in self.limitations))
        if self.extra:
            for k, v in self.extra.items():
                if v is not None and v != "" and v != [] and v != {}:
                    parts.append(f"{k.replace('_', ' ').title()}: {v}")
        return "\n".join(parts)
