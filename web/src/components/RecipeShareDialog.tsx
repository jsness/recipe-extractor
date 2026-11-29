import { useRef, useState } from "react";
import { Alert, Button, Divider, Group, Loader, Modal, Stack, Text, TextInput } from "@mantine/core";
import type { Profile, RecipeShare } from "../types";
import { CopyRecipeToProfile } from "./CopyRecipeToProfile";

type RecipeShareDialogProps = {
  recipeId: string;
  profileId: string;
  title: string;
  profiles: Profile[];
};

type ShareMethod = "GET" | "PUT" | "POST" | "DELETE";

export const RecipeShareDialog = ({
  recipeId, profileId, title, profiles,
}: RecipeShareDialogProps) => {
  const [opened, setOpened] = useState(false);
  const [share, setShare] = useState<RecipeShare>();
  const [pending, setPending] = useState<ShareMethod | null>(null);
  const [error, setError] = useState("");
  const [feedback, setFeedback] = useState("");
  const linkInput = useRef<HTMLInputElement>(null);
  const shareURL = share?.url;

  const requestShare = async (method: ShareMethod) => {
    setPending(method);
    setError("");
    setFeedback("");
    try {
      const response = await fetch(`/api/v1/recipes/${recipeId}/share`, {
        method,
        headers: { "X-Profile-Id": profileId },
      });
      if (!response.ok) {
        const body = await response.json().catch(() => null) as { error?: string } | null;
        throw new Error(body?.error ?? "Unable to manage the recipe link.");
      }
      const result = await response.json() as RecipeShare;
      setShare({ url: result.url ? new URL(result.url, window.location.origin).href : null });
      if (method === "POST") setFeedback("New link created. The previous link no longer works.");
      if (method === "DELETE") setFeedback("Sharing stopped. The previous link no longer works.");
    } catch (failure) {
      setShare(undefined);
      setError(failure instanceof Error ? failure.message : "Unable to manage the recipe link.");
    } finally {
      setPending(null);
    }
  };

  const openDialog = () => {
    setOpened(true);
    if (!pending) {
      setShare(undefined);
      void requestShare("GET");
    }
  };

  const copyLink = async (url: string) => {
    try {
      await navigator.clipboard.writeText(url);
      setFeedback("Link copied.");
    } catch {
      linkInput.current?.focus();
      linkInput.current?.select();
      setFeedback("Link selected. Copy it from the URL field.");
    }
  };

  const shareLink = async (url: string) => {
    try {
      await navigator.share({ title, url });
    } catch (failure) {
      if (!(failure instanceof DOMException && failure.name === "AbortError")) {
        setFeedback("Could not open the sharing menu. You can copy the link instead.");
      }
    }
  };

  return (
    <>
      <Button variant="light" size="xs" onClick={openDialog}>Share</Button>
      <Modal opened={opened} onClose={() => setOpened(false)} title="Share recipe" centered>
        <Stack gap="sm">
          <CopyRecipeToProfile
            recipeId={recipeId}
            profileId={profileId}
            profiles={profiles}
          />
          <Divider />
          <Text fw={600}>Public link</Text>
          <Text size="sm">Anyone with the link can view this recipe, including its Reminder.</Text>
          {pending === "GET" && <Loader size="sm" aria-label="Loading sharing settings" />}
          {error && (
            <>
              <Alert color="red" role="alert">{error}</Alert>
              <Button variant="light" onClick={() => void requestShare("GET")}>Reload sharing settings</Button>
            </>
          )}
          {shareURL && (
            <>
              <TextInput
                ref={linkInput}
                label="Recipe link"
                value={shareURL}
                readOnly
                onFocus={(event) => event.currentTarget.select()}
              />
              <Group gap="xs">
                <Button disabled={pending != null} onClick={() => void copyLink(shareURL)}>
                  Copy link
                </Button>
                {typeof navigator.share === "function" && (
                  <Button
                    variant="light"
                    disabled={pending != null}
                    onClick={() => void shareLink(shareURL)}
                  >
                    Share via…
                  </Button>
                )}
              </Group>
              <Text c="dimmed" size="sm">
                Stopping sharing or generating a new link invalidates this link.
              </Text>
              <Group gap="xs">
                <Button
                  variant="subtle"
                  disabled={pending != null}
                  loading={pending === "POST"}
                  onClick={() => void requestShare("POST")}
                >
                  Generate new link
                </Button>
                <Button
                  variant="subtle"
                  color="red"
                  disabled={pending != null}
                  loading={pending === "DELETE"}
                  onClick={() => void requestShare("DELETE")}
                >
                  Stop sharing
                </Button>
              </Group>
            </>
          )}
          {shareURL === null && (
            <Button
              loading={pending === "PUT"}
              disabled={pending != null}
              onClick={() => void requestShare("PUT")}
            >
              Enable sharing
            </Button>
          )}
          {feedback && <Text role="status" size="sm">{feedback}</Text>}
        </Stack>
      </Modal>
    </>
  );
};
