ALTER TABLE recipes
  ADD COLUMN share_id UUID NOT NULL DEFAULT gen_random_uuid(),
  ADD COLUMN share_enabled BOOLEAN NOT NULL DEFAULT FALSE,
  ADD CONSTRAINT recipes_share_id_key UNIQUE (share_id);
