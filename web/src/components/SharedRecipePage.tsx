import { useEffect, useState } from "react";
import { Alert, Button, Container, Loader, Stack, Text, Title } from "@mantine/core";
import type { RecipeContent } from "../types";
import { RecipeDetail } from "./RecipeDetail";

type SharedRecipeState =
  | { status: "loading" | "missing" | "error" }
  | { status: "ready"; recipe: RecipeContent };

export const SharedRecipePage = ({ shareId }: { shareId?: string }) => {
  const [state, setState] = useState<SharedRecipeState>({ status: shareId ? "loading" : "missing" });

  useEffect(() => {
    if (!shareId) return;
    const controller = new AbortController();
    const loadRecipe = async () => {
      try {
        const response = await fetch(`/api/public/recipes/${encodeURIComponent(shareId)}`, {
          signal: controller.signal,
          credentials: "omit",
        });
        if (response.status === 404) {
          setState({ status: "missing" });
        } else if (!response.ok) {
          setState({ status: "error" });
        } else {
          const recipe = await response.json() as RecipeContent;
          setState({ status: "ready", recipe });
        }
      } catch {
        if (!controller.signal.aborted) setState({ status: "error" });
      }
    };

    void loadRecipe();
    return () => controller.abort();
  }, [shareId]);

  useEffect(() => {
    const previousTitle = document.title;
    document.title = state.status === "ready" ? `${state.recipe.title} | Recipe Extractor` : "Shared recipe | Recipe Extractor";
    return () => { document.title = previousTitle; };
  }, [state]);

  return (
    <Container component="main" size="sm" py="xl">
      {state.status === "ready" && <RecipeDetail recipe={state.recipe} />}
      {state.status === "loading" && <Loader aria-label="Loading recipe" />}
      {state.status === "missing" && (
        <Stack>
          <Title order={1}>Recipe unavailable</Title>
          <Text>This recipe link may have changed or sharing may have been turned off.</Text>
        </Stack>
      )}
      {state.status === "error" && (
        <Alert color="red" title="Could not load the recipe" role="alert">
          <Button variant="light" onClick={() => window.location.reload()}>Try again</Button>
        </Alert>
      )}
    </Container>
  );
};
