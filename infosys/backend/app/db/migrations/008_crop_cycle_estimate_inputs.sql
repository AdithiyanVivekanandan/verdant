ALTER TABLE crop_cycles
  ADD COLUMN IF NOT EXISTS expected_harvest_date DATE,
  ADD COLUMN IF NOT EXISTS marketable_yield_kg_per_acre DOUBLE PRECISION CHECK (marketable_yield_kg_per_acre >= 0 AND marketable_yield_kg_per_acre < 'Infinity'::double precision),
  ADD COLUMN IF NOT EXISTS selling_price_inr_per_kg DOUBLE PRECISION CHECK (selling_price_inr_per_kg >= 0 AND selling_price_inr_per_kg < 'Infinity'::double precision),
  ADD COLUMN IF NOT EXISTS production_cost_inr DOUBLE PRECISION CHECK (production_cost_inr >= 0 AND production_cost_inr < 'Infinity'::double precision),
  ADD COLUMN IF NOT EXISTS estimate_source VARCHAR(256);
ALTER TABLE irrigation_predictions ALTER COLUMN confidence DROP NOT NULL;
