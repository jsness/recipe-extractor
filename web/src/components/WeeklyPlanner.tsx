import { useEffect, useRef, useState, type ReactNode } from "react";
import { useTimeout } from "@mantine/hooks";
import { Alert, Box, Button, Group, Loader, Paper, Stack, TextInput, Title } from "@mantine/core";
import { WeeklyMenu } from "./WeeklyMenu";
import type { PlannedMeal, RecipeSummary, WeeklyPlan } from "../types";
import "./WeeklyPlanner.css";

export type MenuShortcut = {
  week: string;
  plannedIds: Set<string>;
  disabled: boolean;
  onAdd: (id: string) => void;
};

type Props = {
  showPlanner: boolean;
  onView: (id: string) => void;
  renderLibrary: (menu: MenuShortcut) => ReactNode;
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

const WeeklyPlanWeek = ({
  profileId, recipes, week, onWeekChange, showPlanner, renderLibrary, onView,
}: WeekProps) => {
  const [plan, setPlan] = useState<WeeklyPlan | null>(null);
  const [defaultServings, setDefaultServings] = useState(0);
  const [saved, setSaved] = useState(false);
  const toast = useTimeout(() => setSaved(false), 1800);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  const [loadVersion, setLoadVersion] = useState(0);
  const saving = useRef(false);
  const path = `/api/v1/weekly-plans/${week}`;

  type MealInput = Pick<PlannedMeal, "id" | "recipe_id" | "servings" | "base_servings" | "day">;
  const [failedMeals, setFailedMeals] = useState<MealInput[] | null>(null);

  useEffect(() => {
    const controller = new AbortController();
    fetch(path, { headers: { "X-Profile-Id": profileId }, signal: controller.signal })
      .then(readWeek)
      .then((saved) => {
        if (controller.signal.aborted) return;
        setPlan(saved);
        setDefaultServings(saved.default_servings);
      })
      .catch((error: unknown) => {
        if (!controller.signal.aborted) {
          setError(error instanceof Error ? error.message : "Could not load this week.");
        }
      });
    return () => controller.abort();
  }, [path, profileId, loadVersion]);

  const saveMenu = async (nextMeals: MealInput[]) => {
    if (!plan || saving.current) return;
    saving.current = true;
    setBusy(true);
    setSaved(false);
    setFailedMeals(null);
    setError("");
    try {
      const response = await fetch(path, {
        method: "PUT",
        headers: { "X-Profile-Id": profileId, "Content-Type": "application/json" },
        body: JSON.stringify({
          revision: plan.revision,
          default_servings: defaultServings,
          meals: nextMeals.map(({ id, recipe_id, servings, base_servings, day }) => ({
            id, recipe_id, servings, base_servings, day,
          })),
        }),
      });
      setPlan(await readWeek(response));
      toast.clear();
      toast.start();
      setSaved(true);
    } catch (error) {
      setFailedMeals(nextMeals);
      setError(error instanceof Error ? error.message : "Could not save this week.");
    } finally {
      saving.current = false;
      setBusy(false);
    }
  };

  // A new serving count entered during a write uses the revision returned by that write.
  const servingsPending = !!plan && plan.default_servings !== defaultServings;
  const blockNavigation = busy || (servingsPending && !error);
  useEffect(() => {
    if (!plan || !servingsPending || busy || error) return;
    const timer = window.setTimeout(() => void saveMenu(plan.meals), 400);
    return () => window.clearTimeout(timer);
  }, [plan, defaultServings, servingsPending, busy, error]);

  const reload = () => {
    setPlan(null);
    setError("");
    setFailedMeals(null);
    setLoadVersion((version) => version + 1);
  };

  const meals = plan?.meals ?? [];
  const plannedIds = new Set(meals.map((meal) => meal.recipe_id));
  const addRecipe = (id: string | null) => {
    if (!id || !plan || busy || meals.length >= 35 || plannedIds.has(id)) return;
    void saveMenu([...meals, {
      id: "",
      recipe_id: id,
      base_servings: 0,
      servings: 0,
      day: null,
    }]);
  };

  const feedback = saved && !servingsPending && (
    <Paper role="status" className="menu-toast" shadow="md" withBorder px="md" py="xs">
      Menu saved
    </Paper>
  );

  const errorAlert = error && (
    <Alert color="red" title="Weekly menu">
      <Stack gap="xs">
        {error}
        {failedMeals && (
          <Button
            variant="light"
            w="fit-content"
            size="compact-sm"
            onClick={() => saveMenu(failedMeals)}
          >
            Retry save
          </Button>
        )}
        <Button variant="light" w="fit-content" size="compact-sm" onClick={reload}>
          Reload week
        </Button>
      </Stack>
    </Alert>
  );

  if (!showPlanner) {
    return (
      <>
        {feedback}
        {errorAlert}
        {renderLibrary({
          week,
          plannedIds,
          disabled: !plan || busy || !!error || meals.length >= 35,
          onAdd: addRecipe,
        })}
      </>
    );
  }

  return (
    <Stack gap="lg">
      <Title order={2}>Weekly Menu</Title>
      <Group align="flex-end" gap="xs" wrap="nowrap">
        <Button
          variant="default"
          aria-label="Previous week"
          w={{ base: 44, sm: "auto" }}
          h={44}
          px={{ base: 0, sm: "md" }}
          disabled={blockNavigation}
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
          disabled={blockNavigation}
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
          disabled={blockNavigation}
          onClick={() => onWeekChange(addDays(week, 7))}
        >
          <Box component="span" hiddenFrom="sm" aria-hidden="true" className="weekly-plan-chevron" />
          <Box component="span" visibleFrom="sm">Next week</Box>
        </Button>
      </Group>
      {feedback}
      {errorAlert}
      {!plan && !error && <Loader aria-label="Loading week" size="sm" />}
      {plan && (
        <WeeklyMenu
          week={week}
          recipes={recipes}
          meals={meals}
          defaultServings={defaultServings || ""}
          busy={busy || !!error}
          onServingsChange={(value) => {
            setSaved(false);
            setDefaultServings(Number(value));
          }}
          onMealsChange={saveMenu}
          plannedIds={plannedIds}
          onAdd={addRecipe}
          onView={onView}
        />
      )}
    </Stack>
  );
};

export const WeeklyPlanner = (props: Props) => {
  const [week, setWeek] = useState(() => monday(new Date()));
  return <WeeklyPlanWeek key={week} {...props} week={week} onWeekChange={setWeek} />;
};
