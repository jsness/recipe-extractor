import { useState } from "react";
import { useTimeout } from "@mantine/hooks";
import {
  ActionIcon, Anchor, Badge, Button, Card, Flex, Group, Menu, Modal, NumberInput, Select, Stack,
  Text, Textarea,
} from "@mantine/core";
import type { PlannedMeal, RecipeSummary } from "../types";
import { RecipeReminderText } from "./RecipeReminder";

const weekdays = ["Monday", "Tuesday", "Wednesday", "Thursday", "Friday", "Saturday", "Sunday"]
  .map((label, index) => ({ label, value: String(index) }));

const dayLabel = (meal: PlannedMeal) => meal.day === null ? "Any day" : weekdays[meal.day].label;
const servingLabel = (count: string | number) => `${count} ${count === 1 ? "serving" : "servings"}`;

type Props = {
  week: string;
  recipes: RecipeSummary[];
  meals: PlannedMeal[];
  defaultServings: number | string;
  busy: boolean;
  onServingsChange: (value: number | string) => void;
  onMealsChange: (meals: PlannedMeal[]) => void;
  plannedIds: Set<string>;
  onAdd: (id: string | null) => void;
  onView: (id: string) => void;
};

export const WeeklyMenu = ({
  week,
  recipes,
  meals,
  defaultServings,
  busy,
  onServingsChange,
  onMealsChange,
  plannedIds,
  onAdd,
  onView,
}: Props) => {
  const recipesById = new Map(recipes.map((recipe) => [recipe.id, recipe]));
  const availableRecipes = recipes.filter((recipe) => !plannedIds.has(recipe.id));
  const allAdded = recipes.length > 0 && availableRecipes.length === 0;

  const menuItems = meals.map((meal) => ({
    meal,
    reminder: recipesById.get(meal.recipe_id)?.reminder,
  }));
  const [confirmClear, setConfirmClear] = useState(false);
  const [editing, setEditing] = useState<PlannedMeal | null>(null);
  const [manualCopy, setManualCopy] = useState("");
  const [copied, setCopied] = useState("");
  const copyFeedback = useTimeout(() => setCopied(""), 2000);
  const exportText = [
    `Weekly menu · Week of ${week}`,
    "Ingredient amounts are for the original yield. Reminders are personal notes.",
    ...menuItems.map(({ meal, reminder }) => {
      const original = meal.base_servings || meal.original_servings;
      const target = meal.servings || defaultServings;
      const ingredients = meal.ingredients?.flatMap(({ group, items }) => [
        group && `${group}:`,
        ...(items ?? []).map((item) => `- ${item}`),
      ]);
      return [
        `\n${dayLabel(meal)} · ${meal.title}`,
        `Original yield: ${original ? servingLabel(original) : meal.yield || "unknown"}`,
        `Planned: ${target ? servingLabel(target) : "as written"}`,
        reminder && `Reminder: ${reminder}`,
        ...(ingredients?.length ? ingredients : ["No ingredients recorded"]),
      ].filter(Boolean).join("\n");
    }),
  ].join("\n");

  const copyMenu = async () => {
    try {
      await navigator.clipboard.writeText(exportText);
      setCopied(exportText);
      copyFeedback.clear();
      copyFeedback.start();
    } catch {
      setManualCopy(exportText);
    }
  };

  return (
    <Stack gap="md">
      <Flex direction={{ base: "column", sm: "row" }} gap="sm">
        <Select
          label="Add a recipe"
          placeholder={allAdded ? "All recipes added" : "Search your library"}
          flex={1}
          miw={0}
          data={availableRecipes.map((recipe) => ({ value: recipe.id, label: recipe.title }))}
          searchable
          nothingFoundMessage="No matching recipes"
          value={null}
          onChange={onAdd}
          disabled={busy || allAdded || meals.length >= 35}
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
          allowNegative={false}
          clampBehavior="strict"
          onChange={onServingsChange}
        />
      </Flex>
      {meals.length === 0 && (
        <Text c="dimmed" size="sm">
          {recipes.length ? "Pick five or six meals to start your week." : "Save recipes in your library to plan meals."}
        </Text>
      )}
      <Group justify="space-between" gap="xs">
        <Badge variant="light" size="lg">{meals.length} {meals.length === 1 ? "meal" : "meals"}</Badge>
        {meals.length > 0 && (
          <Button variant="light" onClick={copyMenu}>
            {copied === exportText ? "Copied!" : "Copy menu & ingredients"}
          </Button>
        )}
      </Group>
      {menuItems.map(({ meal, reminder }) => {
        const count = meal.servings || defaultServings
          || meal.base_servings || meal.original_servings;
        return (
          <Card key={meal.id} withBorder padding="sm">
            <Group align="flex-start" wrap="nowrap" gap="xs">
              <Stack gap={4} flex={1} miw={0}>
                {recipesById.has(meal.recipe_id) ? (
                  <Anchor
                    component="button"
                    type="button"
                    fw={600}
                    ta="left"
                    w="fit-content"
                    maw="100%"
                    style={{ overflowWrap: "anywhere" }}
                    onClick={() => onView(meal.recipe_id)}
                  >
                    {meal.title}
                  </Anchor>
                ) : (
                  <Text fw={600} style={{ overflowWrap: "anywhere" }}>{meal.title}</Text>
                )}
                <Text size="sm" c="dimmed">
                  {dayLabel(meal)} · {count ? servingLabel(count) : meal.yield || "As written"}
                </Text>
                {reminder && (
                  <Stack gap={2} mt={4} pl="xs" className="meal-reminder">
                    <Text size="xs" fw={600} c="cyan">Reminder</Text>
                    <RecipeReminderText text={reminder} />
                  </Stack>
                )}
              </Stack>
              <Menu position="bottom-end">
                <Menu.Target>
                  <ActionIcon
                    aria-label={`Options for ${meal.title}`}
                    size={44}
                    variant="subtle"
                    color="gray"
                    disabled={busy}
                  >
                    <Text component="span" fw={700} aria-hidden="true">•••</Text>
                  </ActionIcon>
                </Menu.Target>
                <Menu.Dropdown>
                  <Menu.Item onClick={() => setEditing(meal)}>Edit day & servings</Menu.Item>
                  <Menu.Item
                    color="red"
                    onClick={() => onMealsChange(meals.filter((entry) => entry.id !== meal.id))}
                  >
                    Remove from menu
                  </Menu.Item>
                </Menu.Dropdown>
              </Menu>
            </Group>
          </Card>
        );
      })}
      {meals.length > 0 && (
        <Button
          variant="subtle"
          color="red"
          ml="auto"
          disabled={busy}
          onClick={() => setConfirmClear(true)}
        >
          Clear week
        </Button>
      )}
      <Modal
        opened={confirmClear}
        onClose={() => setConfirmClear(false)}
        title="Clear weekly menu?"
        centered
      >
        <Stack>
          <Text>
            Remove all meals for the week of {new Date(`${week}T12:00:00`).toLocaleDateString()}?
            Your recipes will stay in your library.
          </Text>
          <Group justify="flex-end">
            <Button variant="default" onClick={() => setConfirmClear(false)}>Cancel</Button>
            <Button
              color="red"
              disabled={busy}
              onClick={() => {
                setConfirmClear(false);
                onMealsChange([]);
              }}
            >
              Clear week
            </Button>
          </Group>
        </Stack>
      </Modal>
      <Modal opened={!!editing} onClose={() => setEditing(null)} title={editing?.title} centered>
        {editing && (
          <Stack>
            <Select
              label="Day"
              clearable
              placeholder="Any day"
              data={weekdays}
              value={editing.day === null ? null : String(editing.day)}
              onChange={(day) => setEditing({ ...editing, day: day === null ? null : Number(day) })}
            />
            <NumberInput
              label="Meal serving override"
              placeholder={defaultServings ? `Weekly override (${defaultServings})` : "As written"}
              value={editing.servings || ""}
              min={1}
              max={100}
              allowDecimal={false}
              allowNegative={false}
              onChange={(value) => setEditing({ ...editing, servings: Number(value) })}
            />
            <NumberInput
              label="Original servings"
              description={editing.yield ? `Recipe yield: ${editing.yield}` : undefined}
              placeholder={String(editing.original_servings || "Unknown")}
              value={editing.base_servings || ""}
              min={1}
              max={10000}
              allowDecimal={false}
              allowNegative={false}
              onChange={(value) => setEditing({ ...editing, base_servings: Number(value) })}
            />
            <Button
              disabled={busy}
              onClick={() => {
                onMealsChange(meals.map((meal) => meal.id === editing.id ? editing : meal));
                setEditing(null);
              }}
            >
              Apply changes
            </Button>
          </Stack>
        )}
      </Modal>
      <Modal
        opened={!!manualCopy}
        onClose={() => setManualCopy("")}
        title="Copy menu & ingredients"
        centered
      >
        <Textarea
          label="Select and copy the menu below"
          rows={12}
          readOnly
          value={manualCopy}
          onFocus={(event) => event.currentTarget.select()}
          data-autofocus
        />
      </Modal>
    </Stack>
  );
};
