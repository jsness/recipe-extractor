import React, { useEffect, useMemo, useRef, useState } from "react";
import { Alert, Anchor, Button, Container, Group, Stack, Text, Title } from "@mantine/core";
import {
  ArchivedSnapshotResponse,
  CreateRecipeResponse,
  ExtractionStatusResponse,
  Profile,
  Recipe,
  RecipeSummary,
} from "./types";
import { ExtractForm } from "./components/ExtractForm";
import { ExtractionCard } from "./components/ExtractionCard";
import { ProfilePanel } from "./components/ProfilePanel";
import { RecipeList } from "./components/RecipeList";
import { WeeklyPlanner } from "./components/WeeklyPlanner";
import { RecipeDetail } from "./components/RecipeDetail";
import GithubLogo from "./icons/GithubLogo";
import { loadRecipeSort, RECIPE_SORT_STORAGE_KEY, sortRecipes } from "./utils/sortRecipes";

const EMPTY_RECIPES: RecipeSummary[] = [];
const ACTIVE_PROFILE_STORAGE_KEY = "recipe-extractor.active-profile-id";

export const RecipeApp = () => {
  const [url, setURL] = useState("");
  const [searchQuery, setSearchQuery] = useState("");
  const [sortOrder, setSortOrder] = useState(loadRecipeSort);
  const [profiles, setProfiles] = useState<Profile[]>([]);
  const [activeProfileId, setActiveProfileId] = useState<string | null>(null);
  const [isProfilePanelVisible, setIsProfilePanelVisible] = useState(true);
  const [isLoadingProfiles, setIsLoadingProfiles] = useState(true);
  const [isCreatingProfile, setIsCreatingProfile] = useState(false);
  const [createProfileName, setCreateProfileName] = useState("");
  const [profileError, setProfileError] = useState("");
  const [isSubmitting, setIsSubmitting] = useState(false);
  const [isTryingArchivedVersion, setIsTryingArchivedVersion] = useState(false);
  const [submitError, setSubmitError] = useState("");
  const [extraction, setExtraction] = useState<
    (ExtractionStatusResponse & { inputURL: string }) | null
  >(null);
  const [isExtractionDismissed, setIsExtractionDismissed] = useState(false);
  const [library, setLibrary] = useState<{
    profileId: string;
    recipes: RecipeSummary[];
  } | null>(null);
  const currentLibraryProfile = useRef<string | null>(null);
  const libraryRequest = useRef(0);
  const recipes = library?.profileId === activeProfileId ? library.recipes : EMPTY_RECIPES;
  const [view, setView] = useState<"library" | "planner">("library");
  const showPlanner = view === "planner";
  const [selectedRecipe, setSelectedRecipe] = useState<Recipe | null>(null);
  const [loadingRecipeId, setLoadingRecipeId] = useState<string | null>(null);
  const [newRecipeId, setNewRecipeId] = useState<string | null>(null);
  const recipeContext = useRef(0);

  const terminalStatuses = useMemo(() => new Set(["done", "failed"]), []);
  const normalizedSearchQuery = searchQuery.trim().toLowerCase();
  const activeProfile = useMemo(
    () => profiles.find((profile) => profile.id === activeProfileId) ?? null,
    [activeProfileId, profiles],
  );
  const visibleRecipes = useMemo(() => {
    const matchingRecipes = normalizedSearchQuery === ""
      ? recipes
      : recipes.filter((recipe) => recipe.title.toLowerCase().includes(normalizedSearchQuery));
    return sortRecipes(matchingRecipes, sortOrder);
  }, [normalizedSearchQuery, recipes, sortOrder]);

  useEffect(() => {
    try {
      window.localStorage.setItem(RECIPE_SORT_STORAGE_KEY, sortOrder);
    } catch {
      // Keep the selected order for this session when storage is unavailable.
    }
  }, [sortOrder]);

  const profileHeaders = (profileId: string) => ({
    "X-Profile-Id": profileId,
  });

  const loadProfiles = async () => {
    const res = await fetch("/api/v1/profiles");
    if (!res.ok) {
      throw new Error(`Failed to load profiles (${res.status})`);
    }

    const profileList = (await res.json()) as Profile[];
    setProfiles(profileList);

    const storedProfileId = window.localStorage.getItem(ACTIVE_PROFILE_STORAGE_KEY);
    if (storedProfileId && profileList.some((profile) => profile.id === storedProfileId)) {
      setActiveProfileId(storedProfileId);
      setIsProfilePanelVisible(false);
      return;
    }

    if (storedProfileId) {
      window.localStorage.removeItem(ACTIVE_PROFILE_STORAGE_KEY);
    }
    setActiveProfileId(null);
    setIsProfilePanelVisible(true);
  };

  const loadRecipes = async (profileId: string) => {
    if (currentLibraryProfile.current !== profileId) return;
    const request = ++libraryRequest.current;
    const res = await fetch("/api/v1/recipes", {
      headers: profileHeaders(profileId),
    });
    if (!res.ok) {
      throw new Error(`Failed to load recipes (${res.status})`);
    }
    const list = (await res.json()) as RecipeSummary[];
    if (request === libraryRequest.current && currentLibraryProfile.current === profileId) {
      setLibrary({ profileId, recipes: list });
    }
  };

  useEffect(() => {
    loadProfiles()
      .catch((error) => {
        const message = error instanceof Error ? error.message : "Unknown profile load error";
        setProfileError(message);
      })
      .finally(() => setIsLoadingProfiles(false));
  }, []);

  useEffect(() => {
    if (!activeProfileId || !extraction || terminalStatuses.has(extraction.status)) {
      return;
    }

    const interval = setInterval(async () => {
      try {
        const res = await fetch(`/api/v1/recipe-extractions/${extraction.id}`, {
          headers: profileHeaders(activeProfileId),
        });
        if (!res.ok) {
          throw new Error(`Status check failed (${res.status})`);
        }
        const body = (await res.json()) as ExtractionStatusResponse;
        setExtraction({ ...body, inputURL: extraction.inputURL });
        if (body.status === "done" && body.recipe_id) {
          await loadRecipes(activeProfileId);
          setNewRecipeId(body.recipe_id);
        }
      } catch (error) {
        const message = error instanceof Error ? error.message : "Unknown polling error";
        setSubmitError(message);
      }
    }, 1500);

    return () => clearInterval(interval);
  }, [activeProfileId, extraction, terminalStatuses]);

  useEffect(() => {
    if (extraction?.status === "done") {
      setURL((currentURL) => currentURL === extraction.inputURL ? "" : currentURL);
    }
  }, [extraction]);

  useEffect(() => {
    currentLibraryProfile.current = activeProfileId;
    setIsExtractionDismissed(false);
    if (activeProfileId == null) {
      ++libraryRequest.current;
      setLibrary(null);
      setSelectedRecipe(null);
      setExtraction(null);
      setNewRecipeId(null);
      return;
    }

    window.localStorage.setItem(ACTIVE_PROFILE_STORAGE_KEY, activeProfileId);
    setSelectedRecipe(null);
    setExtraction(null);
    setNewRecipeId(null);
    setSearchQuery("");
    setSubmitError("");

    loadRecipes(activeProfileId).catch((error) => {
      const message = error instanceof Error ? error.message : "Unknown recipe load error";
      setSubmitError(message);
    });
  }, [activeProfileId]);

  const handleSubmit = async (event: React.FormEvent<HTMLFormElement>) => {
    if (!activeProfileId) {
      setSubmitError("Select a profile before extracting recipes.");
      return;
    }

    event.preventDefault();

    let parsedURL: URL;
    try {
      parsedURL = new URL(url);
      if (parsedURL.protocol !== "http:" && parsedURL.protocol !== "https:") {
        throw new Error("URL must start with http:// or https://");
      }
    } catch {
      setSubmitError("Please enter a valid URL.");
      return;
    }

    await submitExtraction(parsedURL.toString());
  };

  const submitExtraction = async (
    sourceURL: string,
    options?: { clearCurrentExtraction?: boolean; inputURL?: string },
  ) => {
    if (!activeProfileId) {
      setSubmitError("Select a profile before extracting recipes.");
      return;
    }

    const shouldClearCurrentExtraction = options?.clearCurrentExtraction ?? true;
    setSubmitError("");
    if (shouldClearCurrentExtraction) {
      setExtraction(null);
    }
    setNewRecipeId(null);
    setIsSubmitting(true);
    try {
      const res = await fetch("/api/v1/recipes", {
        method: "POST",
        headers: {
          "Content-Type": "application/json",
          ...profileHeaders(activeProfileId),
        },
        body: JSON.stringify({ url: sourceURL }),
      });

      if (!res.ok) {
        let message = `Create request failed (${res.status})`;
        try {
          const body = await res.json();
          if (body.error) message = body.error;
        } catch {
          // ignore JSON parse failures for error handling
        }
        throw new Error(message);
      }

      const body = (await res.json()) as CreateRecipeResponse;
      setExtraction({
        id: body.extraction_id,
        source_url: sourceURL,
        status: body.status,
        inputURL: options?.inputURL ?? url,
      });
      setIsExtractionDismissed(false);
    } catch (error) {
      const message = error instanceof Error ? error.message : "Unknown request error";
      setSubmitError(message);
    } finally {
      setIsSubmitting(false);
    }
  };

  const handleTryArchivedVersion = async () => {
    if (!activeProfileId || !extraction?.source_url) {
      return;
    }

    setSubmitError("");
    setIsTryingArchivedVersion(true);

    try {
      const lookupURL = new URL("/api/v1/archived-snapshot", window.location.origin);
      lookupURL.searchParams.set("url", extraction.source_url);

      const res = await fetch(lookupURL.toString());
      if (!res.ok) {
        let message = `Archived snapshot lookup failed (${res.status})`;
        try {
          const body = await res.json();
          if (body.error) {
            message = body.error;
          }
        } catch {
          // ignore JSON parse failures for error handling
        }
        throw new Error(message);
      }

      const body = (await res.json()) as ArchivedSnapshotResponse;
      await submitExtraction(body.archived_url, {
        clearCurrentExtraction: false,
        inputURL: extraction.inputURL,
      });
    } catch (error) {
      const message = error instanceof Error
        ? error.message
        : "Unknown archived snapshot lookup error";
      setSubmitError(message);
    } finally {
      setIsTryingArchivedVersion(false);
    }
  };

  const handleViewRecipe = async (id: string) => {
    if (!activeProfileId) {
      return;
    }

    const context = ++recipeContext.current;
    setLoadingRecipeId(id);
    try {
      const res = await fetch(`/api/v1/recipes/${id}`, {
        headers: profileHeaders(activeProfileId),
      });
      if (!res.ok) {
        throw new Error(`Failed to load recipe (${res.status})`);
      }
      const recipe = (await res.json()) as Recipe;
      if (context === recipeContext.current) setSelectedRecipe(recipe);
    } catch {
      if (context === recipeContext.current) setSubmitError("Could not open this recipe.");
    } finally {
      if (context === recipeContext.current) setLoadingRecipeId(null);
    }
  };

  const handleSaveReminder = async (id: string, reminder: string) => {
    if (!activeProfileId) throw new Error("Select a profile before saving a reminder.");
    const context = recipeContext.current;
    const res = await fetch(`/api/v1/recipes/${id}/reminder`, {
      method: "PATCH",
      headers: { "Content-Type": "application/json", ...profileHeaders(activeProfileId) },
      body: JSON.stringify({ reminder }),
    });
    if (!res.ok) {
      let message = `Unable to save reminder (${res.status})`;
      try {
        const body = await res.json();
        if (typeof body.error === "string") message = body.error;
      } catch {
        // Keep the status message when the response has no JSON body.
      }
      throw new Error(message);
    }
    const updatedRecipe = (await res.json()) as Recipe;
    setLibrary((current) => {
      if (!current || current.profileId !== activeProfileId) return current;
      return {
        ...current,
        recipes: current.recipes.map((recipe) =>
          recipe.id === id ? { ...recipe, reminder: updatedRecipe.reminder } : recipe),
      };
    });
    if (context !== recipeContext.current) return false;
    setSelectedRecipe((current) => current?.id === id ? updatedRecipe : current);
    return true;
  };

  const handleDeleteRecipe = async (id: string) => {
    if (!activeProfileId) {
      return;
    }

    ++recipeContext.current;
    setSubmitError("");

    try {
      const res = await fetch(`/api/v1/recipes/${id}`, {
        method: "DELETE",
        headers: profileHeaders(activeProfileId),
      });
      if (!res.ok) {
        throw new Error(`Failed to delete recipe (${res.status})`);
      }

      setSelectedRecipe(null);
      if (newRecipeId === id) {
        setNewRecipeId(null);
      }
      await loadRecipes(activeProfileId);
    } catch (error) {
      const message = error instanceof Error ? error.message : "Unknown delete error";
      setSubmitError(message);
    }
  };

  const handleCreateProfile = async (event: React.FormEvent<HTMLFormElement>) => {
    event.preventDefault();
    setProfileError("");

    const name = createProfileName.trim();
    if (name === "") {
      setProfileError("Profile name is required.");
      return;
    }

    setIsCreatingProfile(true);
    try {
      const res = await fetch("/api/v1/profiles", {
        method: "POST",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify({ name }),
      });
      if (!res.ok) {
        let message = `Create profile failed (${res.status})`;
        try {
          const body = await res.json();
          if (body.error) {
            message = body.error;
          }
        } catch {
          // ignore JSON parse failures for error handling
        }
        throw new Error(message);
      }

      const profile = (await res.json()) as Profile;
      setProfiles((current) => [...current, profile]);
      ++recipeContext.current;
      setActiveProfileId(profile.id);
      setIsProfilePanelVisible(false);
      setCreateProfileName("");
    } catch (error) {
      const message = error instanceof Error ? error.message : "Unknown profile creation error";
      setProfileError(message);
    } finally {
      setIsCreatingProfile(false);
    }
  };

  const isPolling = extraction != null && !terminalStatuses.has(extraction.status);
  const closeRecipe = () => {
    ++recipeContext.current;
    setSelectedRecipe(null);
    setLoadingRecipeId(null);
  };
  const handleSelectProfile = (profileId: string | null) => {
    ++recipeContext.current;
    setLoadingRecipeId(null);
    setView("library");
    setActiveProfileId(profileId);
    setIsProfilePanelVisible(profileId == null);
  };

  return (
    <Container size={showPlanner ? "md" : "sm"} pt="xl">
      <Stack gap="lg">
        <div>
          <Group justify="space-between" align="flex-start">
            <div>
              <Title order={1}>Recipe Extractor</Title>
              <Text c="dimmed">
                {activeProfile
                  ? `Active profile: ${activeProfile.name}`
                  : "Choose a profile before loading recipes or extracting new ones."}
              </Text>
            </div>
            {activeProfile && !isProfilePanelVisible && (
              <Button
                size="compact-xs"
                variant="subtle"
                onClick={() => setIsProfilePanelVisible(true)}
              >
                Switch Profile
              </Button>
            )}
          </Group>
        </div>

        {isProfilePanelVisible && (
          <ProfilePanel
            profiles={profiles}
            activeProfileId={activeProfileId}
            isLoadingProfiles={isLoadingProfiles}
            isCreatingProfile={isCreatingProfile}
            createProfileName={createProfileName}
            setCreateProfileName={setCreateProfileName}
            onSelectProfile={handleSelectProfile}
            onCreateProfile={handleCreateProfile}
          />
        )}

        {profileError && (
          <Alert color="red" title="Profile Error" withCloseButton onClose={() => setProfileError("")}>
            {profileError}
          </Alert>
        )}

        {activeProfileId && (
          <Group gap="xs" aria-label="Recipe app views">
            <Button
              variant={showPlanner ? "subtle" : "light"}
              aria-pressed={!showPlanner}
              onClick={() => {
                closeRecipe();
                setView("library");
              }}
            >
              Recipes
            </Button>
            <Button
              variant={showPlanner ? "light" : "subtle"}
              aria-pressed={showPlanner}
              onClick={() => {
                closeRecipe();
                setView("planner");
              }}
            >
              Weekly Menu
            </Button>
          </Group>
        )}

        {!showPlanner && activeProfileId && (
          <ExtractForm
            url={url}
            setURL={setURL}
            onSubmit={handleSubmit}
            isSubmitting={isSubmitting}
          />
        )}

        {submitError && (
          <Alert color="red" title="Error" withCloseButton onClose={() => setSubmitError("")}>
            {submitError}
          </Alert>
        )}

        {extraction && !isExtractionDismissed && (
          <ExtractionCard
            extraction={extraction}
            isPolling={isPolling}
            onDismiss={() => setIsExtractionDismissed(true)}
            isTryingArchivedVersion={isTryingArchivedVersion}
            onTryArchivedVersion={handleTryArchivedVersion}
          />
        )}

        {activeProfileId && selectedRecipe ? (
          <RecipeDetail
            key={`${activeProfileId}:${selectedRecipe.id}`}
            recipe={selectedRecipe}
            library={{
              profileId: activeProfileId,
              profiles,
              recipeId: selectedRecipe.id,
              relatedRecipes: selectedRecipe.related_recipes,
              onBack: closeRecipe,
              backLabel: showPlanner ? "Back to Weekly Menu" : "Back to recipes",
              onDelete: handleDeleteRecipe,
              onSelectRecipe: handleViewRecipe,
              onSaveReminder: handleSaveReminder,
            }}
          />
        ) : null}

        {activeProfileId && (
          <WeeklyPlanner
            key={activeProfileId}
            profileId={activeProfileId}
            recipes={recipes}
            showPlanner={showPlanner && !selectedRecipe}
            onView={handleViewRecipe}
            renderLibrary={(menu) => !selectedRecipe && (
              (recipes.length > 0 || searchQuery.trim() !== "") && (
                <RecipeList
                  menu={menu}
                  recipes={visibleRecipes}
                  loadingRecipeId={loadingRecipeId}
                  onView={handleViewRecipe}
                  newRecipeId={newRecipeId}
                  searchQuery={searchQuery}
                  setSearchQuery={setSearchQuery}
                  sortOrder={sortOrder}
                  onSortChange={setSortOrder}
                />
              )
            )}
          />
        )}

        {!showPlanner && activeProfileId && recipes.length === 0 && searchQuery.trim() === "" && !selectedRecipe && !isLoadingProfiles && (
          <Text c="dimmed" size="sm">
            No recipes saved for this profile yet.
          </Text>
        )}

        <Group justify="center">
          <Anchor
            href="https://github.com/jsness/recipe-extractor"
            target="_blank"
            c="dimmed"
          >
            <GithubLogo />
          </Anchor>
        </Group>
      </Stack>
    </Container>
  );
};
