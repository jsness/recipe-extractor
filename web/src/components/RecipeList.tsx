import { useEffect, useRef } from "react";
import { emptySearch, ingredients, PAGE_SIZE, useRecipeSearch, type SearchState } from "../utils/useRecipeSearch";
import {
  ActionIcon, Alert, Badge, Button, Card, Flex, Group, Pagination, Select, SimpleGrid, Stack,
  Text, TextInput, Title, Tooltip,
} from "@mantine/core";
import type { MenuShortcut } from "./WeeklyPlanner";
import { RecipeSummary } from "../types";
import { isRecipeSort, RECIPE_SORT_OPTIONS, type RecipeSort } from "../utils/sortRecipes";

type RecipeListProps = {
  menu: MenuShortcut;
  recipes: RecipeSummary[];
  loadingRecipeId: string | null;
  onView: (id: string) => void;
  newRecipeId?: string | null;
  profileId: string;
  search: SearchState;
  setSearch: (value: SearchState) => void;
  sortOrder: RecipeSort;
  onSortChange: (value: RecipeSort) => void;
};

const RecipeActionIcon = ({ action }: { action: "view" | "add" | "planned" }) => (
  <svg
    aria-hidden="true"
    width="22"
    height="22"
    viewBox="0 0 24 24"
    fill="none"
    stroke="currentColor"
    strokeWidth="1.8"
    strokeLinecap="round"
    strokeLinejoin="round"
  >
    {action === "view" ? (
      <>
        <path d="M2 12s3.5-7 10-7 10 7 10 7-3.5 7-10 7S2 12 2 12Z" />
        <circle cx="12" cy="12" r="3" />
      </>
    ) : (
      <>
        <rect x="3" y="4" width="18" height="17" rx="3" />
        <path d="M8 2v4m8-4v4M3 9h18" />
        <path d={action === "planned" ? "m8.5 15 2.5 2.5 4.5-5" : "M9 15h6m-3-3v6"} />
      </>
    )}
  </svg>
);

const RecipeActions = ({
  recipe, menu, loadingRecipeId, onView,
}: Pick<RecipeListProps, "menu" | "loadingRecipeId" | "onView"> & { recipe: RecipeSummary }) => {
  const planned = menu.plannedIds.has(recipe.id);
  const menuLabel = planned ? "On menu" : "Add to menu";

  return (
    <Group gap={4} wrap="nowrap">
      <Tooltip label={menuLabel} withArrow>
        <ActionIcon
          size={44}
          radius="md"
          variant="subtle"
          aria-label={`${menuLabel}: ${recipe.title}`}
          disabled={planned || menu.disabled}
          style={planned ? { color: "var(--mantine-color-teal-5)", background: "transparent" } : undefined}
          onClick={() => menu.onAdd(recipe.id)}
        >
          <RecipeActionIcon action={planned ? "planned" : "add"} />
        </ActionIcon>
      </Tooltip>
      <Tooltip label="View recipe" withArrow>
        <ActionIcon
          size={44}
          radius="md"
          variant="light"
          aria-label={`View recipe: ${recipe.title}`}
          loading={loadingRecipeId === recipe.id}
          onClick={() => onView(recipe.id)}
        >
          <RecipeActionIcon action="view" />
        </ActionIcon>
      </Tooltip>
    </Group>
  );
};

export const RecipeList = ({
  menu,
  recipes,
  loadingRecipeId,
  onView,
  newRecipeId,
  profileId,
  search,
  setSearch,
  sortOrder,
  onSortChange,
}: RecipeListProps) => {
  const top = useRef<HTMLDivElement>(null);
  const { filtered, data, error, retry, invalid } = useRecipeSearch(
    profileId, recipes, search, sortOrder,
  );
  const update = (patch: Partial<SearchState>) => setSearch({ ...search, page: 1, ...patch });
  const filters = [
    search.include.trim(), search.exclude.trim(), search.presence, search.reminder.trim(),
  ].filter(Boolean).length;
  const pages = data && Math.max(1, Math.ceil(data.total / PAGE_SIZE));
  useEffect(() => {
    if (pages && search.page > pages) setSearch({ ...search, page: pages });
  }, [pages, search, setSearch]);

  return (
    <Stack gap="xs" ref={top}>
      <Group justify="space-between" gap="xs">
        <Title order={3}>Recipes</Title>
        <Text size="sm" c="dimmed">
          Menu for week of {new Date(`${menu.week}T12:00:00`).toLocaleDateString(undefined, {
            month: "short", day: "numeric",
          })}
        </Text>
      </Group>
      {menu.plannedIds.size >= 35 && (
        <Text size="sm">This menu is full (35 meals).</Text>
      )}
      <Flex direction={{ base: "column", sm: "row" }} align="end" gap="xs">
        <TextInput
          label="Search recipes"
          value={search.q}
          onChange={(event) => update({ q: event.currentTarget.value })}
          placeholder="Title, ingredient or reminder"
          maxLength={150}
          w="100%"
          miw={0}
        />
        <Group gap="xs" wrap="nowrap" w={{ base: "100%", sm: "auto" }}>
          <Select
            label="Sort by"
            data={filtered ? [{ value: "relevance", label: "Relevance" }, ...RECIPE_SORT_OPTIONS] : RECIPE_SORT_OPTIONS}
            value={filtered ? search.sort : sortOrder}
            onChange={(value) => {
              if (!isRecipeSort(value) && value !== "relevance") return;
              if (filtered) update({ sort: value });
              else if (value !== "relevance") {
                onSortChange(value);
                update({});
              }
            }}
            allowDeselect={false}
            miw={0}
            w={{ base: "100%", sm: 230 }}
          />
          <Button
            variant={search.expanded || filters ? "light" : "default"}
            aria-expanded={search.expanded}
            onClick={() => setSearch({ ...search, expanded: !search.expanded })}
            style={{ alignSelf: "end", flexShrink: 0 }}
          >
            Filters{filters > 0 && ` (${filters})`}
          </Button>
        </Group>
      </Flex>
      {search.expanded && (
        <Card withBorder radius="md" padding="sm">
          <SimpleGrid cols={{ base: 1, sm: 2 }} spacing="sm">
            <Stack gap="xs">
              <TextInput
                label="Include ingredients"
                placeholder="Chicken, spinach"
                description="Separate ingredients with commas"
                value={search.include}
                maxLength={150}
                onChange={(event) => update({ include: event.currentTarget.value })}
              />
              {ingredients(search.include).length > 1 && (
                <Select
                  aria-label="Match ingredients"
                  data={[{ value: "all", label: "Match all ingredients" }, { value: "any", label: "Match any ingredient" }]}
                  value={search.match}
                  allowDeselect={false}
                  onChange={(value) => update({ match: value ?? "all" })}
                />
              )}
            </Stack>
            <TextInput
              label="Exclude ingredients"
              description="Hide recipes containing any of these"
              placeholder="Mushrooms, celery"
              value={search.exclude}
              maxLength={150}
              onChange={(event) => update({ exclude: event.currentTarget.value })}
            />
            <Select
              label="Reminders"
              data={[
                { value: "either", label: "All recipes" },
                { value: "true", label: "With a reminder" },
                { value: "false", label: "Without a reminder" },
              ]}
              value={search.presence || "either"}
              allowDeselect={false}
              onChange={(value) => update({
                presence: value === "either" ? "" : value ?? "",
                reminder: value === "false" ? "" : search.reminder,
              })}
            />
            <TextInput
              label="Reminder contains"
              placeholder="Double the tomato"
              disabled={search.presence === "false"}
              value={search.reminder}
              maxLength={150}
              onChange={(event) => update({ reminder: event.currentTarget.value })}
            />
          </SimpleGrid>
        </Card>
      )}
      <Group justify="space-between" mih={26}>
        <Text size="sm" c="dimmed" role="status">
          {error ? "" : !data ? "Searching…" : data.total === 0 ? "No matching recipes" :
            `${data.total} recipe${data.total === 1 ? "" : "s"}`}
        </Text>
        {(filtered || filters > 0) && (
          <Button variant="subtle" size="compact-sm" onClick={() => setSearch(emptySearch)}>Clear search</Button>
        )}
      </Group>
      {error && (
        <Alert color="red">
          {error}
          {!invalid && (
            <Button variant="subtle" size="compact-sm" onClick={retry}>Retry</Button>
          )}
        </Alert>
      )}
      {data?.results.map((recipe) => (
        <Card key={recipe.id} withBorder radius="md" padding="sm">
          <Flex align="center" gap="xs">
            <Stack gap={4} style={{ flex: 1, minWidth: 0 }}>
              <Group gap="xs">
                <Text style={{ flex: 1, overflowWrap: "anywhere" }}>{recipe.title}</Text>
                {recipe.id === newRecipeId && (
                  <Badge color="cyan" variant="light" size="xs" style={{ flexShrink: 0 }}>New</Badge>
                )}
              </Group>
              {recipe.matched_ingredients?.map((line) => (
                <Text key={line} size="sm" c="gray.5" style={{ overflowWrap: "anywhere" }}>{line}</Text>
              ))}
              {recipe.matched_reminder && (
                <Text size="sm" c="gray.5" style={{ overflowWrap: "anywhere" }}>Reminder: {recipe.reminder}</Text>
              )}
            </Stack>
            <RecipeActions
              recipe={recipe}
              menu={menu}
              loadingRecipeId={loadingRecipeId}
              onView={onView}
            />
          </Flex>
        </Card>
      ))}
      {pages && pages > 1 && (
        <Pagination
          total={pages}
          value={search.page}
          onChange={(page) => {
            update({ page });
            top.current?.scrollIntoView({ block: "start" });
          }}
          siblings={0}
          size="sm"
          mx="auto"
        />
      )}
    </Stack>
  );
};
