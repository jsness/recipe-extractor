import { useEffect, useMemo, useRef, useState } from "react";
import { Anchor, Badge, Button, Divider, Group, List, NumberInput, Paper, Stack, Text, Title } from "@mantine/core";
import type { Profile, RecipeContent, RelatedRecipe } from "../types";
import { RecipeReminder, RecipeReminderText } from "./RecipeReminder";
import { RecipeShareDialog } from "./RecipeShareDialog";
import { printRecipe } from "../utils/printRecipe";
import { extractServingCount, scaleIngredientGroups } from "../utils/servingScaler";

type RecipeDetailProps = {
  recipe: RecipeContent;
  library?: {
    recipeId: string;
    profileId: string;
    profiles: Profile[];
    relatedRecipes?: RelatedRecipe[];
    onBack: () => void;
    backLabel: string;
    onDelete: (id: string) => Promise<void>;
    onSelectRecipe: (id: string) => void;
    onSaveReminder: (id: string, reminder: string) => Promise<boolean>;
  };
};

const formatServingCount = (value: number) => {
  const rounded = Math.round(value);
  return Math.abs(value - rounded) < 0.00001 ? String(rounded) : String(value);
};

export const RecipeDetail = ({ recipe, library }: RecipeDetailProps) => {
  const [isEditingReminder, setIsEditingReminder] = useState(false);
  const addReminderRef = useRef<HTMLButtonElement>(null);
  const baseServingCount = useMemo(() => extractServingCount(recipe.yield), [recipe.yield]);
  const [targetServingCount, setTargetServingCount] = useState<number | null>(baseServingCount);
  const timeEntries = recipe.times ? Object.entries(recipe.times) : [];
  const activeServingCount = targetServingCount ?? baseServingCount;
  const ingredientScale = baseServingCount && activeServingCount
    ? activeServingCount / baseServingCount
    : 1;
  const scaledIngredientGroups = useMemo(
    () => scaleIngredientGroups(recipe.ingredients, ingredientScale),
    [ingredientScale, recipe.ingredients],
  );
  const scaledYield = baseServingCount && activeServingCount
    ? `${formatServingCount(activeServingCount)} servings`
    : recipe.yield;
  const isScaled = baseServingCount != null
    && activeServingCount != null
    && Math.abs(activeServingCount - baseServingCount) > 0.00001;

  useEffect(() => {
    setTargetServingCount(baseServingCount);
  }, [baseServingCount]);

  const updateTargetServingCount = (value: number | string) => {
    setTargetServingCount(typeof value === "number" ? value : baseServingCount);
  };

  const adjustTargetServingCount = (delta: number) => {
    if (!baseServingCount) {
      return;
    }

    const nextServingCount = Math.max(
      1,
      Math.min(999, (activeServingCount ?? baseServingCount) + delta),
    );
    setTargetServingCount(nextServingCount);
  };

  const handleDelete = async () => {
    if (!library) return;
    const confirmed = window.confirm(`Delete "${recipe.title}"? This cannot be undone.`);
    if (!confirmed) {
      return;
    }

    await library.onDelete(library.recipeId);
  };

  return (
    <Stack gap="lg">
      <Group justify={library ? "space-between" : "flex-end"} align="center">
        {library && (
          <Button variant="subtle" size="sm" onClick={library.onBack} w="fit-content" px={0}>
            ← {library.backLabel}
          </Button>
        )}
        <Group gap="xs">
          {library && !recipe.reminder && !isEditingReminder && (
            <Button ref={addReminderRef} variant="light" size="xs" onClick={() => setIsEditingReminder(true)}>
              Add Reminder
            </Button>
          )}
          {library && (
            <RecipeShareDialog
              recipeId={library.recipeId}
              profileId={library.profileId}
              title={recipe.title}
              profiles={library.profiles}
            />
          )}
          <Button
            variant="light"
            size="xs"
            onClick={() => printRecipe({
              ...recipe,
              ingredients: scaledIngredientGroups,
              yield: isScaled ? scaledYield : recipe.yield,
            })}
          >
            Print
          </Button>
        </Group>
      </Group>

      <div>
        <Title order={library ? 2 : 1}>{recipe.title}</Title>
        {recipe.source_url && (
          <Anchor href={recipe.source_url} target="_blank" rel="noreferrer" size="sm" c="dimmed" lineClamp={1}>
            {recipe.source_url}
          </Anchor>
        )}
      </div>

      {(recipe.yield || timeEntries.length > 0) && (
        <Group gap="xs">
          {recipe.yield && <Badge variant="light">{isScaled ? scaledYield : recipe.yield}</Badge>}
          {timeEntries.map(([key, value]) => (
            <Badge key={key} variant="outline">{key}: {value}</Badge>
          ))}
        </Group>
      )}

      {library ? (
        <RecipeReminder
          reminder={recipe.reminder}
          isEditing={isEditingReminder}
          onEditingChange={setIsEditingReminder}
          onSave={(reminder) => library.onSaveReminder(library.recipeId, reminder)}
          onFocusAdd={() => addReminderRef.current?.focus()}
        />
      ) : recipe.reminder && (
        <Paper withBorder p="md" bg="transparent">
          <Stack gap="sm">
            <Title order={4}>Reminder</Title>
            <RecipeReminderText text={recipe.reminder} />
          </Stack>
        </Paper>
      )}

      <div>
        <Group justify="space-between" align="flex-end" mb="xs">
          <Title order={4}>Ingredients</Title>
          {(baseServingCount != null || library) && (
            <Group gap={6} align="flex-end" wrap="nowrap">
              <Button
                variant="light"
                size="md"
                px="sm"
                disabled={!baseServingCount || (activeServingCount ?? 1) <= 1}
                aria-label="Decrease servings"
                onClick={() => adjustTargetServingCount(-1)}
              >
                -
              </Button>
              <NumberInput
                label="Servings"
                value={targetServingCount ?? ""}
                min={1}
                max={999}
                step={1}
                allowDecimal={false}
                hideControls
                disabled={!baseServingCount}
                w={92}
                size="md"
                inputMode="numeric"
                onChange={updateTargetServingCount}
              />
              <Button
                variant="light"
                size="md"
                px="sm"
                disabled={!baseServingCount || (activeServingCount ?? 999) >= 999}
                aria-label="Increase servings"
                onClick={() => adjustTargetServingCount(1)}
              >
                +
              </Button>
              <Button
                variant="subtle"
                size="md"
                px="sm"
                disabled={!baseServingCount || !isScaled}
                onClick={() => setTargetServingCount(baseServingCount)}
              >
                Reset
              </Button>
            </Group>
          )}
        </Group>
        {library && !baseServingCount && (
          <Text c="dimmed" size="xs" mb="xs">
            Add a numeric yield to this recipe to scale ingredient amounts.
          </Text>
        )}
        <Stack gap="sm">
          {scaledIngredientGroups.map((group, i) => (
            <div key={i}>
              {group.group && (
                <Text fw={600} size="sm" mb={4}>{group.group}</Text>
              )}
              <List size="sm" spacing={2}>
                {group.items.map((item, j) => (
                  <List.Item key={j}>{item}</List.Item>
                ))}
              </List>
            </div>
          ))}
        </Stack>
      </div>

      <Divider />

      <div>
        <Title order={4} mb="xs">Instructions</Title>
        <List type="ordered" size="sm" spacing="xs">
          {recipe.instructions.map((step, i) => (
            <List.Item key={i}>{step}</List.Item>
          ))}
        </List>
      </div>

      {recipe.notes && (
        <>
          <Divider />
          <div>
            <Title order={4} mb="xs">Notes</Title>
            <Text size="sm">{recipe.notes}</Text>
          </div>
        </>
      )}

      {library?.relatedRecipes?.some((r) => r.relationship === "component") && (
        <>
          <Divider />
          <div>
            <Title order={4} mb="xs">Sub-recipes</Title>
            <Stack gap={4}>
              {library.relatedRecipes
                .filter((r) => r.relationship === "component")
                .map((r) => (
                  <Button
                    key={r.id}
                    variant="subtle"
                    size="sm"
                    onClick={() => library.onSelectRecipe(r.id)}
                    justify="flex-start"
                    px={0}
                  >
                    {r.title}
                  </Button>
                ))}
            </Stack>
          </div>
        </>
      )}

      {library?.relatedRecipes?.some((r) => r.relationship === "used_in") && (
        <>
          <Divider />
          <div>
            <Title order={4} mb="xs">Used in</Title>
            <Stack gap={4}>
              {library.relatedRecipes
                .filter((r) => r.relationship === "used_in")
                .map((r) => (
                  <Button
                    key={r.id}
                    variant="subtle"
                    size="sm"
                    onClick={() => library.onSelectRecipe(r.id)}
                    justify="flex-start"
                    px={0}
                  >
                    {r.title}
                  </Button>
                ))}
            </Stack>
          </div>
        </>
      )}

      {library && (
        <>
          <Divider />
          <Group justify="flex-end">
            <Button color="red" variant="light" size="xs" onClick={() => void handleDelete()}>
              Delete recipe
            </Button>
          </Group>
        </>
      )}
    </Stack>
  );
};
