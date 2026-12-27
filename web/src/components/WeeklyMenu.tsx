import { useRef } from "react";
import { Badge, Button, Card, Flex, Group, NumberInput, Paper, Select, Stack, Text, Title } from "@mantine/core";
import type { PlannedMeal, RecipeSummary } from "../types";
import { RecipeReminderText } from "./RecipeReminder";

export type DraftMeal = PlannedMeal & { key: string };

const weekdays = ["Monday", "Tuesday", "Wednesday", "Thursday", "Friday", "Saturday", "Sunday"]
  .map((label, index) => ({ label, value: String(index) }));

type Props = {
  recipes: RecipeSummary[];
  meals: DraftMeal[];
  defaultServings: number | string;
  busy: boolean;
  dirty: boolean;
  onServingsChange: (value: number | string) => void;
  onMealsChange: (meals: DraftMeal[]) => void;
  onSave: () => void;
  onDiscard: () => void;
};

export const WeeklyMenu = ({
  recipes,
  meals,
  defaultServings,
  busy,
  dirty,
  onServingsChange,
  onMealsChange,
  onSave,
  onDiscard,
}: Props) => {
  const nextDraftKey = useRef(0);
  const recipesById = new Map(recipes.map((recipe) => [recipe.id, recipe]));

  const addRecipe = (id: string | null) => {
    const recipe = id ? recipesById.get(id) : undefined;
    if (!recipe) return;
    onMealsChange([...meals, {
      key: `draft-${nextDraftKey.current++}`,
      id: "",
      recipe_id: recipe.id,
      title: recipe.title,
      yield: null,
      original_servings: recipe.original_servings ?? 0,
      base_servings: 0,
      servings: 0,
      day: null,
    }]);
  };

  const updateMeal = (key: string, changes: Partial<DraftMeal>) => {
    onMealsChange(meals.map((meal) => meal.key === key ? { ...meal, ...changes } : meal));
  };

  const menuItems = meals.map((meal) => ({
    meal,
    reminder: recipesById.get(meal.recipe_id)?.reminder,
  }));
  const defaultValid = defaultServings === "" || (typeof defaultServings === "number"
    && Number.isInteger(defaultServings) && defaultServings >= 1 && defaultServings <= 100);

  return (
    <Stack gap="md">
      <Group justify="space-between" align="center">
        <Title order={3}>Menu</Title>
        <Badge variant="light" size="lg">{meals.length} {meals.length === 1 ? "meal" : "meals"}</Badge>
      </Group>
      <Flex direction={{ base: "column", sm: "row" }} gap="sm">
        <Select
          label="Add a recipe"
          placeholder="Search your library"
          flex={1}
          miw={0}
          data={recipes.map((recipe) => ({ value: recipe.id, label: recipe.title }))}
          searchable
          nothingFoundMessage="No matching recipes"
          value={null}
          onChange={addRecipe}
          disabled={busy || meals.length >= 35}
        />
        <NumberInput
          label="Weekly serving override"
          placeholder="Use each recipe’s yield"
          flex={1}
          miw={0}
          value={defaultServings}
          min={1}
          max={100}
          allowDecimal={false}
          disabled={busy}
          onChange={onServingsChange}
        />
      </Flex>
      {meals.length === 0 && (
        <Text c="dimmed" size="sm">
          {recipes.length ? "Pick five or six meals to start your week." : "Save recipes in your library to plan meals."}
        </Text>
      )}
      {menuItems.map(({ meal, reminder }) => (
        <Card key={meal.key} withBorder padding="sm">
          <Stack gap="xs">
            <Group justify="space-between" align="flex-start">
              <Text fw={600} style={{ flex: 1, minWidth: 0 }}>{meal.title}</Text>
              <Button
                variant="subtle"
                color="red"
                size="compact-sm"
                aria-label={`Remove ${meal.title}`}
                disabled={busy}
                onClick={() => onMealsChange(meals.filter((entry) => entry.key !== meal.key))}
              >
                Remove
              </Button>
            </Group>
            {reminder && (
              <Paper p="xs" withBorder>
                <Text size="xs" fw={600}>Recipe reminder</Text>
                <RecipeReminderText text={reminder} />
              </Paper>
            )}
            <Group grow align="flex-start">
              <Select
                label="Day"
                size="sm"
                clearable
                placeholder="Any day"
                data={weekdays}
                value={meal.day === null ? null : String(meal.day)}
                disabled={busy}
                onChange={(day) => updateMeal(meal.key, { day: day === null ? null : Number(day) })}
              />
              <NumberInput
                label="Meal serving override"
                size="sm"
                placeholder={defaultServings
                  ? `Weekly override (${defaultServings})`
                  : meal.base_servings || meal.original_servings
                    ? `Recipe yield (${meal.base_servings || meal.original_servings})`
                    : "As written"}
                value={meal.servings || ""}
                min={1}
                max={100}
                allowDecimal={false}
                disabled={busy}
                onChange={(value) => updateMeal(meal.key, {
                  servings: typeof value === "number" ? value : 0,
                })}
              />
            </Group>
            {meal.id && (
              <Group align="flex-end" wrap="wrap">
                <NumberInput
                  label="Original servings"
                  size="sm"
                  placeholder={meal.original_servings > 0 ? String(meal.original_servings) : "Unknown"}
                  value={meal.base_servings || ""}
                  min={1}
                  max={10000}
                  allowDecimal={false}
                  disabled={busy}
                  onChange={(value) => updateMeal(meal.key, {
                    base_servings: typeof value === "number" ? value : 0,
                  })}
                />
                <Text size="sm" c="dimmed" pb={6}>
                  {meal.yield ? `Recipe yield: ${meal.yield}` : "Recipe has no yield"}
                  {!meal.original_servings && !meal.base_servings && " · Uses quantities as written"}
                </Text>
              </Group>
            )}
          </Stack>
        </Card>
      ))}
      {dirty && (
        <Group justify="flex-end">
          <Button variant="subtle" disabled={busy} onClick={onDiscard}>Discard edits</Button>
          <Button disabled={!defaultValid} loading={busy} onClick={onSave}>Save menu</Button>
        </Group>
      )}
    </Stack>
  );
};
