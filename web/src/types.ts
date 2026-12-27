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
  original_servings?: number;
  reminder?: string;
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

export type PlannedMeal = {
  id: string;
  recipe_id: string;
  title: string;
  yield: string | null;
  servings: number;
  base_servings: number;
  original_servings: number;
  day: number | null;
};

export type GroceryStatus = "needed" | "pantry" | "purchased";

export type GrocerySource = {
  id: string;
  recipe: string;
  group: string;
  original: string;
  display: string;
  options?: string[];
  choice?: string;
  to_taste?: boolean;
  min: number;
  max: number;
};

export type GroceryItem = {
  id: string;
  name: string;
  aisle: string;
  group?: string;
  kind?: "choice" | "optional" | "pantry_prompt" | "unmeasured";
  unit: string;
  package_size?: string;
  min: number;
  max: number;
  on_hand: number;
  purchased_amount: number;
  remaining_min: number;
  remaining_max: number;
  review: boolean;
  manual: boolean;
  status: GroceryStatus;
  recheck: boolean;
  previous_min: number;
  previous_max: number;
  sources: GrocerySource[];
};

export type WeeklyPlan = {
  week_start: string;
  revision: number;
  default_servings: number;
  meals: PlannedMeal[];
  groceries: GroceryItem[];
  grocery_suggestions_available: boolean;
};

export type GrocerySuggestion = {
  correction: string;
  saved: boolean;
};

export type GroceryEdit = {
  action: "add" | "remove" | "status" | "pantry_amount"
    | "correct" | "choose" | "refresh" | "confirm_suggestion"
    | "purchase_amount" | "clear_purchases" | "organize";
  id?: string;
  value?: string;
};
