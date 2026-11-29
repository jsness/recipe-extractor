import { useState } from "react";
import type { FormEvent } from "react";
import { Alert, Button, Select, Stack, Text } from "@mantine/core";
import type { Profile } from "../types";

type CopyRecipeToProfileProps = {
  recipeId: string;
  profileId: string;
  profiles: Profile[];
};

type CopyFeedback = { kind: "success" | "duplicate" | "error"; message: string };

export const CopyRecipeToProfile = ({
  recipeId, profileId, profiles,
}: CopyRecipeToProfileProps) => {
  const [destinationId, setDestinationId] = useState<string | null>(null);
  const [isCopying, setIsCopying] = useState(false);
  const [feedback, setFeedback] = useState<CopyFeedback | null>(null);

  const destinations = profiles.filter((profile) => profile.id !== profileId);
  const destination = destinations.find((profile) => profile.id === destinationId);

  const copyRecipe = async (event: FormEvent<HTMLFormElement>) => {
    event.preventDefault();
    if (!destination || isCopying) return;
    setIsCopying(true);
    setFeedback(null);
    try {
      const response = await fetch(`/api/v1/recipes/${recipeId}/copy`, {
        method: "POST",
        headers: { "Content-Type": "application/json", "X-Profile-Id": profileId },
        body: JSON.stringify({ destination_profile_id: destination.id }),
      });
      if (response.status === 409) {
        setFeedback({ kind: "duplicate", message: "Already in this profile." });
        return;
      }
      if (!response.ok) {
        const body = await response.json().catch(() => null) as { error?: string } | null;
        throw new Error(body?.error ?? "Unable to copy the recipe.");
      }
      setFeedback({ kind: "success", message: `Copied to ${destination.name}.` });
    } catch (failure) {
      setFeedback({
        kind: "error",
        message: failure instanceof Error ? failure.message : "Unable to copy the recipe.",
      });
    } finally {
      setIsCopying(false);
    }
  };

  return (
    <Stack gap="xs">
      <Text fw={600}>Copy to profile</Text>
      {destinations.length === 0 ? (
        <Text size="sm" c="dimmed">Add another profile to copy this recipe.</Text>
      ) : (
        <form onSubmit={(event) => void copyRecipe(event)}>
          <Stack gap="sm" align="stretch">
            <Select
              label="Destination profile"
              placeholder="Select a profile"
              data={destinations.map((profile) => ({ value: profile.id, label: profile.name }))}
              value={destinationId}
              disabled={isCopying}
              onChange={(value) => {
                setDestinationId(value);
                setFeedback(null);
              }}
            />
            <Button type="submit" variant="light" w="fit-content" disabled={!destination} loading={isCopying}>
              Copy recipe
            </Button>
            {feedback?.kind === "error" && <Alert color="red" role="alert">{feedback.message}</Alert>}
            {feedback && feedback.kind !== "error" && <Text size="sm" role="status">{feedback.message}</Text>}
          </Stack>
        </form>
      )}
    </Stack>
  );
};
