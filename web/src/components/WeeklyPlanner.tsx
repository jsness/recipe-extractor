import { useEffect, useRef, useState } from "react";
import { Alert, Box, Button, Group, Loader, Stack, Tabs, TextInput, Title } from "@mantine/core";
import { GroceryChecklist } from "./GroceryChecklist";
import { WeeklyMenu, type DraftMeal } from "./WeeklyMenu";
import type { GroceryEdit, GrocerySuggestion, RecipeSummary, WeeklyPlan } from "../types";
import "./WeeklyPlanner.css";

type Props = {
  profileId: string;
  recipes: RecipeSummary[];
};

const dateKey = (date: Date) => [
  String(date.getFullYear()).padStart(4, "0"),
  String(date.getMonth() + 1).padStart(2, "0"),
  String(date.getDate()).padStart(2, "0"),
].join("-");

const monday = (date: Date) => {
  date.setDate(date.getDate() - (date.getDay() + 6) % 7);
  return dateKey(date);
};

const addDays = (key: string, days: number) => {
  const date = new Date(`${key}T12:00:00`);
  date.setDate(date.getDate() + days);
  return dateKey(date);
};

const readWeek = async (response: Response): Promise<WeeklyPlan> => {
  const body = await response.json();
  if (!response.ok) throw new Error(body.error ?? "Could not load or save this week.");
  return body as WeeklyPlan;
};

type WeekProps = Props & {
  week: string;
  onWeekChange: (week: string) => void;
};

const WeeklyPlanWeek = ({ profileId, recipes, week, onWeekChange }: WeekProps) => {
  const [plan, setPlan] = useState<WeeklyPlan | null>(null);
  const [meals, setMeals] = useState<DraftMeal[]>([]);
  const [defaultServings, setDefaultServings] = useState<number | string>("");
  const [view, setView] = useState<string | null>("menu");
  const [dirty, setDirty] = useState(false);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  const [loadVersion, setLoadVersion] = useState(0);
  const saving = useRef(false);
  const path = `/api/v1/weekly-plans/${week}`;

  const resetDraft = (saved: WeeklyPlan) => {
    setMeals(saved.meals.map((meal) => ({ ...meal, key: meal.id })));
    setDefaultServings(saved.default_servings || "");
    setDirty(false);
  };

  useEffect(() => {
    const controller = new AbortController();
    fetch(path, { headers: { "X-Profile-Id": profileId }, signal: controller.signal })
      .then(readWeek)
      .then((saved) => {
        if (controller.signal.aborted) return;
        setPlan(saved);
        resetDraft(saved);
      })
      .catch((error: unknown) => {
        if (!controller.signal.aborted) {
          setError(error instanceof Error ? error.message : "Could not load this week.");
        }
      });
    return () => controller.abort();
  }, [path, profileId, loadVersion]);

  const updateWeek = async (method: "PUT" | "PATCH", body: object) => {
    if (!plan || saving.current) return false;
    saving.current = true;
    setBusy(true);
    setError("");
    try {
      const response = await fetch(method === "PATCH" ? `${path}/groceries` : path, {
        method,
        headers: { "X-Profile-Id": profileId, "Content-Type": "application/json" },
        body: JSON.stringify({ ...body, revision: plan.revision }),
      });
      const saved = await readWeek(response);
      setPlan(saved);
      resetDraft(saved);
      return true;
    } catch (error) {
      setError(error instanceof Error ? error.message : "Could not save this week.");
      return false;
    } finally {
      saving.current = false;
      setBusy(false);
    }
  };

  const suggestGrocery = async (id: string, signal: AbortSignal): Promise<GrocerySuggestion> => {
    const response = await fetch(`${path}/groceries/suggestion`, {
      method: "POST",
      headers: { "X-Profile-Id": profileId, "Content-Type": "application/json" },
      body: JSON.stringify({ id, revision: plan?.revision }),
      signal,
    });
    const body = await response.json();
    if (!response.ok) throw new Error(body.error ?? "Could not suggest a correction.");
    return body as GrocerySuggestion;
  };

  const reload = () => {
    if (dirty && !window.confirm("Discard your unsaved menu edits and reload this week?")) return;
    setPlan(null);
    setError("");
    setDirty(false);
    setLoadVersion((version) => version + 1);
  };

  const saveMenu = () => {
    void updateWeek("PUT", {
      default_servings: defaultServings || 0,
      meals: meals.map(({ id, recipe_id, servings, base_servings, day }) => ({
        id, recipe_id, servings, base_servings, day,
      })),
    });
  };

  const unscaledOverrides = plan?.meals.filter((meal) =>
    (meal.servings || plan.default_servings) && !meal.original_servings && !meal.base_servings,
  ).length ?? 0;
  return (
    <Stack gap="lg">
      <Title order={2}>Weekly Plan</Title>
      <Group align="flex-end" gap="xs" wrap="nowrap">
        <Button
          variant="default"
          aria-label="Previous week"
          w={{ base: 44, sm: "auto" }}
          h={44}
          px={{ base: 0, sm: "md" }}
          disabled={dirty || busy}
          onClick={() => onWeekChange(addDays(week, -7))}
        >
          <Box
            component="span"
            hiddenFrom="sm"
            aria-hidden="true"
            className="weekly-plan-chevron"
            data-direction="previous"
          />
          <Box component="span" visibleFrom="sm">Previous week</Box>
        </Button>
        <TextInput
          type="date"
          label="Week of"
          flex="1 1 10rem"
          miw={0}
          maw={{ sm: 180 }}
          styles={{ input: { height: 44 } }}
          min="0001-01-01"
          max="9999-12-31"
          value={week}
          disabled={dirty || busy}
          onChange={(event) => {
            const value = event.currentTarget.value;
            if (/^\d{4}-\d{2}-\d{2}$/.test(value)) {
              onWeekChange(monday(new Date(`${value}T12:00:00`)));
            }
          }}
        />
        <Button
          variant="default"
          aria-label="Next week"
          w={{ base: 44, sm: "auto" }}
          h={44}
          px={{ base: 0, sm: "md" }}
          disabled={dirty || busy}
          onClick={() => onWeekChange(addDays(week, 7))}
        >
          <Box component="span" hiddenFrom="sm" aria-hidden="true" className="weekly-plan-chevron" />
          <Box component="span" visibleFrom="sm">Next week</Box>
        </Button>
      </Group>
      {error && (
        <Alert color="red" title="Weekly plan">
          <Stack gap="xs">
            {error}
            <Button variant="light" w="fit-content" size="compact-sm" onClick={reload}>
              Reload week
            </Button>
          </Stack>
        </Alert>
      )}
      {!plan && !error && <Loader aria-label="Loading week" size="sm" />}
      {plan && (
        <Tabs value={view} onChange={setView} keepMounted={false}>
          <Tabs.List mb="md">
            <Tabs.Tab value="menu" disabled={busy}>Menu</Tabs.Tab>
            <Tabs.Tab value="pantry" disabled={dirty || busy}>Pantry Check</Tabs.Tab>
            <Tabs.Tab value="shop" disabled={dirty || busy}>Shop</Tabs.Tab>
          </Tabs.List>
          <Tabs.Panel value="menu">
            <WeeklyMenu
              recipes={recipes}
              meals={meals}
              defaultServings={defaultServings}
              busy={busy}
              dirty={dirty}
              onServingsChange={(value) => {
                setDefaultServings(value);
                setDirty(true);
              }}
              onMealsChange={(value) => {
                setMeals(value);
                setDirty(true);
              }}
              onSave={saveMenu}
              onDiscard={() => resetDraft(plan)}
            />
          </Tabs.Panel>
          {(view === "pantry" || view === "shop") && (
            <Tabs.Panel value={view}>
              <Stack gap="md">
                {unscaledOverrides > 0 && (
                  <Alert color="yellow" title="Some serving overrides need an original yield">
                    {unscaledOverrides} {unscaledOverrides === 1 ? "meal needs" : "meals need"} an original
                    serving count to scale. You can enter it in Menu.
                  </Alert>
                )}
                <GroceryChecklist
                  key={view}
                  view={view}
                  items={plan.groceries}
                  canRefresh={plan.meals.length > 0}
                  error={error}
                  busy={busy}
                  onEdit={(edit: GroceryEdit) => updateWeek("PATCH", edit)}
                  onSuggest={plan.grocery_suggestions_available ? suggestGrocery : undefined}
                />
              </Stack>
            </Tabs.Panel>
          )}
        </Tabs>
      )}
    </Stack>
  );
};

export const WeeklyPlanner = (props: Props) => {
  const [week, setWeek] = useState(() => monday(new Date()));
  return <WeeklyPlanWeek key={week} {...props} week={week} onWeekChange={setWeek} />;
};
