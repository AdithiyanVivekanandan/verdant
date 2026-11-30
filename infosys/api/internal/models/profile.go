package models

import "time"

// Profile is the application-level profile linked to Supabase auth.users.id.
type Profile struct {
	ID                     string    `json:"id"`
	SupabaseUserID         string    `json:"supabase_user_id"`
	FullName               string    `json:"full_name"`
	Email                  string    `json:"email"`
	PreferredLanguage      string    `json:"preferred_language"`
	ThemePreference        string    `json:"theme_preference"`
	LocationLabel          string    `json:"location_label,omitempty"`
	WaterSource            string    `json:"water_source,omitempty"`
	DailyWaterBudgetLitres *float64  `json:"daily_water_budget_litres,omitempty"`
	FarmingPractice        string    `json:"farming_practice,omitempty"`
	BudgetTier             string    `json:"budget_tier,omitempty"`
	CreatedAt              time.Time `json:"created_at"`
	UpdatedAt              time.Time `json:"updated_at"`
}
