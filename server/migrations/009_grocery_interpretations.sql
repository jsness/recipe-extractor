CREATE TABLE grocery_interpretations (
  profile_id UUID NOT NULL REFERENCES profiles(id) ON DELETE CASCADE,
  recipe_id UUID NOT NULL,
  source_line TEXT NOT NULL CHECK (octet_length(source_line) BETWEEN 1 AND 500),
  correction TEXT NOT NULL CHECK (octet_length(correction) BETWEEN 1 AND 500),
  PRIMARY KEY (profile_id, recipe_id, source_line)
);
