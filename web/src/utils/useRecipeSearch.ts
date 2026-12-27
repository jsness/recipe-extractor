import { useEffect, useMemo, useState } from "react";
import type { RecipeSummary, RecipeSearchPage } from "../types";
import { sortRecipes, type RecipeSort } from "./sortRecipes";

export const PAGE_SIZE = 20;
export const emptySearch = {
  q: "", include: "", exclude: "", match: "all", reminder: "", presence: "",
  expanded: false, page: 1, sort: "relevance" as RecipeSort | "relevance",
};
export type SearchState = typeof emptySearch;

export const ingredients = (value: string) => value.split(",").map((term) => term.trim()).filter(Boolean);

export function useRecipeSearch(
  profileId: string, library: RecipeSummary[], search: SearchState, browseSort: RecipeSort,
) {
  const [response, setResponse] = useState<{
    key: string;
    library: RecipeSummary[];
    data?: RecipeSearchPage;
    error?: string;
  }>();
  const [attempt, setAttempt] = useState(0);
  const params = new URLSearchParams();
  if (search.q.trim()) params.set("q", search.q.trim());
  if (search.reminder.trim()) params.set("reminder", search.reminder.trim());
  if (search.presence) params.set("has_reminder", search.presence);
  const include = ingredients(search.include);
  const exclude = ingredients(search.exclude);
  include.forEach((term) => params.append("include", term));
  exclude.forEach((term) => params.append("exclude", term));
  const filtered = params.size > 0;
  const offset = (search.page - 1) * PAGE_SIZE;
  params.set("match", search.match);
  params.set("sort", search.sort);
  params.set("limit", String(PAGE_SIZE));
  params.set("offset", String(offset));
  const query = params.toString();
  const key = `${profileId}:${attempt}:${query}`;
  const invalid = include.length + exclude.length > 20;

  useEffect(() => {
    if (!filtered || invalid) return;
    const controller = new AbortController();
    const timer = window.setTimeout(async () => {
      try {
        const res = await fetch(`/api/v1/recipes/search?${query}`, {
          headers: { "X-Profile-Id": profileId }, signal: controller.signal,
        });
        if (!res.ok) throw new Error();
        const data = await res.json() as RecipeSearchPage;
        if (!controller.signal.aborted) setResponse({ key, library, data });
      } catch {
        if (!controller.signal.aborted) setResponse({ key, library, error: "Could not search recipes." });
      }
    }, 250);
    return () => {
      window.clearTimeout(timer);
      controller.abort();
    };
  }, [profileId, library, key, query, filtered, invalid]);

  const browse = useMemo(() => sortRecipes(library, browseSort), [library, browseSort]);
  const current = response?.key === key && response.library === library ? response : undefined;
  const data: RecipeSearchPage | undefined = filtered ? current?.data : {
    results: browse.slice(offset, offset + PAGE_SIZE), total: browse.length,
  };
  return {
    filtered, data, invalid,
    error: invalid ? "Use up to 20 ingredients across both filters." : filtered && current?.error,
    retry: () => setAttempt((value) => value + 1),
  };
}
