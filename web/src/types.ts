export type CreateRecipeResponse = {
  extraction_id: string;
  status: string;
};

export type Profile = {
  id: string;
  name: string;
  created_at: string;
};

export type ExtractionStatusResponse = {
  id: string;
  source_url: string;
  status: string;
  recipe_id?: string;
  error_message?: string;
  can_try_archived_source?: boolean;
};

export type ArchivedSnapshotResponse = {
  archived_url: string;
  timestamp: string;
};

export type RecipeSummary = {
  id: string;
  title: string;
  created_at: string;
};

export type IngredientGroup = {
  group: string;
  items: string[];
};

export type RelatedRecipe = {
  id: string;
  title: string;
  relationship: "component" | "used_in";
};

export type RecipeContent = {
  title: string;
  ingredients: IngredientGroup[];
  instructions: string[];
  yield?: string;
  times?: Record<string, string>;
  notes?: string;
  reminder?: string;
  source_url: string;
};

export type Recipe = RecipeContent & {
  id: string;
  created_at: string;
  related_recipes?: RelatedRecipe[];
};

export type RecipeShare = {
  url: string | null;
};
