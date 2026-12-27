import { useEffect, useRef, useState } from "react";
import {
  Accordion, Alert, Badge, Button, Card, Checkbox, Group, Loader, Modal, NativeSelect, Stack, Text,
  TextInput, Title,
} from "@mantine/core";
import type { GroceryEdit, GroceryItem, GrocerySource, GrocerySuggestion } from "../types";

type Props = {
  view: "pantry" | "shop";
  items: GroceryItem[];
  error: string;
  busy: boolean;
  canRefresh: boolean;
  onEdit: (edit: GroceryEdit) => Promise<boolean>;
  onSuggest?: (id: string, signal: AbortSignal) => Promise<GrocerySuggestion>;
};

const amount = new Intl.NumberFormat(undefined, { maximumSignificantDigits: 5 });
const fractions: [number, string][] = [
  [1 / 8, "⅛"], [1 / 4, "¼"], [1 / 3, "⅓"], [3 / 8, "⅜"], [1 / 2, "½"],
  [5 / 8, "⅝"], [2 / 3, "⅔"], [3 / 4, "¾"], [7 / 8, "⅞"],
];

const displayAmount = (value: number) => {
  const whole = Math.floor(value);
  const fraction = fractions.find(([part]) => Math.abs(part - (value - whole)) < 1e-9);
  if (!fraction) return amount.format(value);
  return whole ? `${amount.format(whole)}${fraction[1]}` : fraction[1];
};

const pluralUnits: Record<string, string> = {
  cup: "cups", clove: "cloves", slice: "slices", bunch: "bunches",
  head: "heads", stalk: "stalks", sprig: "sprigs",
  rib: "ribs", strip: "strips", packet: "packets",
  can: "cans", jar: "jars", bag: "bags", package: "packages", bottle: "bottles",
};

const countedNames: Record<string, string> = {
  onion: "onions", egg: "eggs", carrot: "carrots", tomato: "tomatoes",
  potato: "potatoes", lemon: "lemons", lime: "limes", pepper: "peppers",
  breast: "breasts", avocado: "avocados", apple: "apples",
  cucumber: "cucumbers", shallot: "shallots", tortilla: "tortillas", shell: "shells",
};

const quantity = (min: number, max: number, unit: string) => {
  let range = displayAmount(max);
  if (min !== max) range = min === 0 ? `Up to ${range}` : `${displayAmount(min)}–${range}`;
  const unitLabel = max > 1 ? pluralUnits[unit] ?? unit : unit;
  return [range, unitLabel].filter(Boolean).join(" ");
};

const groceryTitle = (item: GroceryItem, min = item.min, max = item.max) => {
  if (item.review || item.manual || !max) return item.name;

  const amount = quantity(min, max, item.unit);
  const total = item.package_size ? `${amount} (${item.package_size} each)` : amount;
  const finalWord = item.name.slice(item.name.lastIndexOf(" ") + 1);
  const plural = countedNames[finalWord];
  if (!item.unit && max > 1 && plural) {
    return `${total} ${item.name.slice(0, -finalWord.length)}${plural}`;
  }
  return `${total} ${item.name}`;
};

type RowProps = {
  item: GroceryItem;
  view: Props["view"];
  busy: boolean;
  onEdit: Props["onEdit"];
  onCorrect: (source: GrocerySource) => void;
  onAmount: (item: GroceryItem, mode: "pantry" | "purchase") => void;
  onSuggest?: (source: GrocerySource) => void;
};

const GroceryRow = ({
  item, view, busy, onEdit, onCorrect, onAmount, onSuggest,
}: RowProps) => {
  const status = view === "pantry" ? "pantry" : "purchased";
  const checked = item.status === status;
  const canCheck = item.kind !== "choice" && (item.status === "needed" || checked);
  const showOptions = item.sources.some((source) => source.options?.length);
  const checkboxLabel = view === "pantry" ? "Have enough" : "Purchased";
  const pantryAmountLabel = item.on_hand > 0 ? "Edit pantry amount" : "Enter pantry amount";
  const canEnterAmount = view === "pantry" && !item.manual && !item.review
    && item.kind !== "choice" && item.max > 0;
  const shoppingAmount = quantity(item.remaining_min, item.remaining_max, item.unit);
  let title = groceryTitle(item);
  if (view === "shop" && item.remaining_max > 0) {
    title = groceryTitle(item, item.remaining_min, item.remaining_max);
  } else if (view === "shop" && item.purchased_amount > 0) {
    title = groceryTitle(item, item.purchased_amount, item.purchased_amount);
  }
  const coverage: string[] = [];
  if (item.on_hand > 0) coverage.push(`${quantity(item.on_hand, item.on_hand, item.unit)} on hand`);
  if (item.purchased_amount > 0 && (view === "pantry" || !checked)) {
    const purchased = quantity(item.purchased_amount, item.purchased_amount, item.unit);
    coverage.push(`${purchased} already purchased`);
  }
  if (coverage.length && view === "shop") coverage.push(`${quantity(item.min, item.max, item.unit)} needed`);
  if (coverage.length && view === "pantry" && item.remaining_max > 0) {
    coverage.push(`${shoppingAmount} to buy`);
  }
  const toggleCheck = () => {
    if (view === "shop" && !checked && item.remaining_min !== item.remaining_max) {
      onAmount(item, "purchase");
      return;
    }
    void onEdit({ action: "status", id: item.id, value: checked ? "needed" : status });
  };
  return (
    <Card withBorder padding="sm">
      <Stack gap="xs">
        <Group align="flex-start" justify="space-between">
          <Stack gap={4} style={{ flex: 1, minWidth: 0 }}>
            <Text fw={600} style={{ overflowWrap: "anywhere" }}>{title}</Text>
            {coverage.length > 0 && <Text size="sm" c="dimmed">{coverage.join(" · ")}</Text>}
            {item.review && <Badge color="orange" variant="light" w="fit-content">Needs review</Badge>}
            {(item.kind === "unmeasured" || (item.kind === "optional" && !item.max)) && (
              <Text size="sm" c="dimmed">Amount unspecified</Text>
            )}
            {item.kind === "optional" && (
              <Text size="sm" c="dimmed">Optional · {item.aisle}</Text>
            )}
            {item.kind === "pantry_prompt" && <Text size="sm" c="dimmed">To taste</Text>}
            {item.recheck && (
              <Text size="sm" c="orange">
                Recheck quantity.
                {item.previous_max > 0 && ` Previously ${quantity(item.previous_min, item.previous_max, item.unit)}.`}
              </Text>
            )}
          </Stack>
          {canCheck && (
            <Checkbox
              label={checkboxLabel}
              aria-label={`${checkboxLabel} – ${title}`}
              checked={checked}
              disabled={busy}
              onChange={toggleCheck}
            />
          )}
        </Group>
        {canEnterAmount && (
          <Button
            variant="subtle"
            size="compact-xs"
            w="fit-content"
            disabled={busy}
            aria-label={`${pantryAmountLabel} for ${groceryTitle(item)}`}
            onClick={() => onAmount(item, "pantry")}
          >
            {pantryAmountLabel}
          </Button>
        )}
        {item.purchased_amount > 0 && item.status !== "purchased" && (
          <Button
            variant="subtle"
            size="compact-xs"
            w="fit-content"
            disabled={busy}
            onClick={() => void onEdit({ action: "clear_purchases", id: item.id })}
          >
            Clear recorded purchases
          </Button>
        )}
        {item.manual && (
          <Button
            variant="subtle"
            color="red"
            size="compact-xs"
            w="fit-content"
            disabled={busy}
            onClick={() => void onEdit({ action: "remove", id: item.id })}
          >
            Remove item
          </Button>
        )}
        {item.sources.length > 0 && (
          <details open={item.review || showOptions || undefined}>
            <Text component="summary" size="sm" style={{ cursor: "pointer" }}>
              {item.sources.length === 1 ? "Recipe source" : `${item.sources.length} recipe contributions`}
            </Text>
            <Stack gap="xs" mt="xs">
              {item.sources.map((source) => (
                <Group key={source.id} gap="xs" justify="space-between" align="flex-start">
                  <Stack gap={1} style={{ flex: 1, minWidth: 0 }}>
                    <Text size="sm" fw={500}>{source.recipe}{source.group && ` · ${source.group}`}</Text>
                    <Text size="sm" c="dimmed" style={{ overflowWrap: "anywhere" }}>
                      {source.original}
                    </Text>
                    {(source.display !== source.original || (!item.review && item.kind !== "choice" && source.max > 0)) && (
                      <Text size="sm">
                        {source.display !== source.original && source.display}
                        {!item.review && source.max > 0 && (
                          <>
                            {source.display !== source.original && " · "}
                            {quantity(source.min, source.max, item.unit)} toward this week
                          </>
                        )}
                      </Text>
                    )}
                    {source.to_taste && item.kind !== "pantry_prompt" && (
                      <Text size="sm" c="dimmed">Adjust to taste</Text>
                    )}
                    {!!source.options?.length && (
                      <NativeSelect
                        label={`Choose for ${source.recipe}`}
                        data={[
                          { value: "", label: "Choose an ingredient" },
                          ...source.options.map((name) => ({ value: name, label: name })),
                        ]}
                        value={source.choice ?? ""}
                        disabled={busy}
                        onChange={(event) => void onEdit({
                          action: "choose", id: source.id, value: event.currentTarget.value,
                        })}
                      />
                    )}
                  </Stack>
                  <Group gap={4}>
                    {item.review && onSuggest && (
                      <Button
                        variant="light"
                        size="compact-xs"
                        disabled={busy}
                        onClick={() => onSuggest(source)}
                      >
                        Suggest with Anthropic
                      </Button>
                    )}
                    <Button
                      variant="subtle"
                      size="compact-xs"
                      disabled={busy}
                      onClick={() => onCorrect(source)}
                    >
                      Correct
                    </Button>
                  </Group>
                </Group>
              ))}
            </Stack>
          </details>
        )}
      </Stack>
    </Card>
  );
};

export const GroceryChecklist = ({
  view, items, error, busy, canRefresh, onEdit, onSuggest,
}: Props) => {
  const [newItem, setNewItem] = useState("");
  const [amountEditor, setAmountEditor] = useState<{
    item: GroceryItem;
    mode: "pantry" | "purchase";
  } | null>(null);
  const [amountText, setAmountText] = useState("");
  const recordingPurchase = amountEditor?.mode === "purchase";
  const [correction, setCorrection] = useState<GrocerySource | null>(null);
  const [correctionText, setCorrectionText] = useState("");
  const [refreshMessage, setRefreshMessage] = useState("");
  const [organizing, setOrganizing] = useState(false);
  const [suggestion, setSuggestion] = useState<GrocerySuggestion | null>(null);
  const [suggestionError, setSuggestionError] = useState("");
  const [suggesting, setSuggesting] = useState(false);
  const suggestionRequest = useRef<AbortController | null>(null);

  useEffect(() => () => suggestionRequest.current?.abort(), []);

  const closeCorrection = () => {
    suggestionRequest.current?.abort();
    suggestionRequest.current = null;
    setCorrection(null);
    setSuggesting(false);
  };

  const openCorrection = async (source: GrocerySource, fetchSuggestion = false) => {
    suggestionRequest.current?.abort();
    setCorrection(source);
    setCorrectionText(source.display);
    setSuggestion(null);
    setSuggestionError("");
    setSuggesting(false);
    if (!onSuggest || !fetchSuggestion) return;

    const request = new AbortController();
    suggestionRequest.current = request;
    setSuggesting(true);
    try {
      const proposed = await onSuggest(source.id, request.signal);
      if (request.signal.aborted) return;
      setSuggestion(proposed);
      setCorrectionText(proposed.correction);
    } catch (failure) {
      if (!request.signal.aborted) {
        setSuggestionError(failure instanceof Error ? failure.message : "Could not suggest a correction.");
      }
    } finally {
      if (!request.signal.aborted) setSuggesting(false);
    }
  };

  const pending = items.filter((item) => item.status === "needed");
  const needsReview = pending.filter((item) => item.review);
  const choices = pending.filter((item) => item.kind === "choice");
  const pantryPrompts = pending.filter((item) => item.kind === "pantry_prompt");
  const optional = pending.filter((item) => item.kind === "optional");
  const remaining = pending.filter((item) => !item.review && (!item.kind || item.kind === "unmeasured"));
  const remainingCount = remaining.length + choices.length + needsReview.length;
  const sections = new Map<string, GroceryItem[]>();
  for (const item of remaining) {
    sections.set(item.aisle, [...sections.get(item.aisle) ?? [], item]);
  }
  const aisles = [...sections].sort(([a], [b]) => {
    if (a === "Other") return 1;
    if (b === "Other") return -1;
    return a.localeCompare(b);
  });

  const completed = [
    { label: "Covered by pantry", items: items.filter((item) => item.status === "pantry") },
    { label: "Purchased", items: items.filter((item) => item.status === "purchased") },
  ].filter((section) => section.items.length > 0);

  const renderRows = (rows: GroceryItem[], mode = view) => rows.map((item) => (
    <GroceryRow
      key={item.id}
      item={item}
      view={mode}
      busy={busy}
      onEdit={onEdit}
      onCorrect={(source) => void openCorrection(source)}
      onAmount={(item, mode) => {
        setAmountEditor({ item, mode });
        const initial = mode === "pantry" ? item.on_hand : item.remaining_max;
        setAmountText(initial > 0 ? initial.toLocaleString("en", {
          useGrouping: false, maximumSignificantDigits: 17,
        }) : "");
      }}
      onSuggest={onSuggest ? (source) => void openCorrection(source, true) : undefined}
    />
  ));

  return (
    <Stack gap="md">
      <Group justify="space-between">
        <Title order={3}>{view === "pantry" ? "Pantry Check" : "Shop"}</Title>
        <Group gap="xs">
          {canRefresh && (
            <Button
              variant="subtle"
              size="compact-sm"
              disabled={busy}
              onClick={async () => {
                setRefreshMessage("");
                if (await onEdit({ action: "refresh" })) setRefreshMessage("Grocery list refreshed.");
              }}
            >
              Refresh list
            </Button>
          )}
          {items.length > 0 && <Badge variant="light">{remainingCount} remaining</Badge>}
        </Group>
      </Group>
      {canRefresh && onSuggest && (
        <Group>
          <Button
            variant="light"
            size="sm"
            loading={organizing}
            disabled={busy}
            onClick={async () => {
              setRefreshMessage("");
              setOrganizing(true);
              try {
                if (await onEdit({ action: "organize" })) setRefreshMessage("Grocery list consolidated.");
              } finally {
                setOrganizing(false);
              }
            }}
          >
            Consolidate with Anthropic
          </Button>
          {organizing && <Text role="status" size="sm" c="dimmed">Reviewing this week’s ingredients…</Text>}
        </Group>
      )}
      {refreshMessage && <Text role="status" size="sm" c="dimmed">{refreshMessage}</Text>}
      {view === "shop" && (
        <form onSubmit={async (event) => {
          event.preventDefault();
          if (newItem.trim() && await onEdit({ action: "add", value: newItem })) setNewItem("");
        }}
        >
          <Group align="flex-end" wrap="nowrap">
            <TextInput
              label="Add a grocery item"
              placeholder="e.g. Milk"
              value={newItem}
              maxLength={500}
              onChange={(event) => setNewItem(event.currentTarget.value)}
              disabled={busy}
              style={{ flex: 1 }}
            />
            <Button type="submit" disabled={busy || !newItem.trim()}>Add</Button>
          </Group>
        </form>
      )}
      {items.length === 0 && <Text c="dimmed">Add and save meals to build your grocery list.</Text>}
      {choices.length > 0 && (
        <Stack gap="xs">
          <Title order={4}>Ingredient choices</Title>
          {renderRows(choices)}
        </Stack>
      )}
      {needsReview.length > 0 && (
        <Stack gap="xs">
          <Group gap="xs">
            <Title order={4}>Needs review</Title>
            <Badge variant="light" color="orange">{needsReview.length}</Badge>
          </Group>
          <Text size="sm" c="dimmed">Check these original lines before shopping.</Text>
          {renderRows(needsReview)}
        </Stack>
      )}
      {pantryPrompts.length > 0 && (
        <Stack gap="xs">
          <Title order={4}>Pantry prompts</Title>
          {renderRows(pantryPrompts, "pantry")}
        </Stack>
      )}
      {aisles.map(([aisle, rows]) => {
        const groups = new Map<string, GroceryItem[]>();
        for (const row of rows) {
          const group = row.group ?? "";
          groups.set(group, [...groups.get(group) ?? [], row]);
        }
        return (
          <Stack key={aisle} gap="xs">
            <Title order={4}>{aisle}</Title>
            {[...groups].map(([group, groupRows]) => group && groupRows.length > 1 ? (
              <Stack key={group} gap="xs">
                <Title order={5}>{group}</Title>
                {renderRows(groupRows)}
              </Stack>
            ) : renderRows(groupRows))}
          </Stack>
        );
      })}
      {optional.length > 0 && (
        <Stack gap="xs">
          <Title order={4}>Optional items</Title>
          {renderRows(optional)}
        </Stack>
      )}
      {completed.length > 0 && (
        <Accordion variant="contained" multiple>
          {completed.map((section) => (
            <Accordion.Item key={section.label} value={section.label}>
              <Accordion.Control>{section.label} ({section.items.length})</Accordion.Control>
              <Accordion.Panel>
                <Stack gap="xs">
                  {renderRows(section.items, section.label === "Purchased" ? "shop" : "pantry")}
                </Stack>
              </Accordion.Panel>
            </Accordion.Item>
          ))}
        </Accordion>
      )}
      <Modal
        opened={amountEditor !== null}
        onClose={() => setAmountEditor(null)}
        title={recordingPurchase ? "Record purchase" : "Pantry amount"}
        closeOnClickOutside={!busy}
        closeOnEscape={!busy}
        withCloseButton={!busy}
      >
        {amountEditor && (
          <form onSubmit={async (event) => {
            event.preventDefault();
            const action = recordingPurchase ? "purchase_amount" : "pantry_amount";
            if (await onEdit({ action, id: amountEditor.item.id, value: amountText })) {
              setAmountEditor(null);
            }
          }}
          >
            <Stack gap="sm">
              {error && <Alert color="red">{error}</Alert>}
              <Text size="sm">
                {recordingPurchase
                  ? groceryTitle(
                    amountEditor.item,
                    amountEditor.item.remaining_min,
                    amountEditor.item.remaining_max,
                  )
                  : groceryTitle(amountEditor.item)}
              </Text>
              <TextInput
                label={recordingPurchase ? "Amount purchased" : "Amount on hand"}
                description={recordingPurchase
                  ? "Enter the amount you bought in the unit shown above."
                  : "Use the unit shown above. Enter a number or fraction, or clear it to reset."}
                placeholder="e.g. 4 or 1/2"
                value={amountText}
                disabled={busy}
                maxLength={64}
                data-autofocus
                onChange={(event) => setAmountText(event.currentTarget.value)}
              />
              <Group justify="flex-end">
                <Button type="submit" loading={busy}>
                  {recordingPurchase ? "Save purchase" : "Save pantry amount"}
                </Button>
              </Group>
            </Stack>
          </form>
        )}
      </Modal>
      <Modal
        opened={correction !== null}
        onClose={closeCorrection}
        title={suggestion || suggesting || suggestionError ? "Review ingredient suggestion" : "Correct ingredient line"}
        closeOnClickOutside={!busy}
        closeOnEscape={!busy}
        withCloseButton={!busy}
      >
        {correction && (
          <form onSubmit={async (event) => {
            event.preventDefault();
            if (suggesting) return;
            const action = suggestion ? "confirm_suggestion" : "correct";
            if (await onEdit({ action, id: correction.id, value: correctionText })) {
              closeCorrection();
            }
          }}
          >
            <Stack gap="sm">
              {error && <Alert color="red">{error}</Alert>}
              <Text size="sm" c="dimmed">{correction.recipe} · {correction.original}</Text>
              {suggesting && (
                <Group gap="xs" role="status">
                  <Loader size="xs" />
                  <Text size="sm">Getting a suggestion from Anthropic…</Text>
                </Group>
              )}
              {suggestionError && <Alert color="yellow">{suggestionError}</Alert>}
              {suggestion && (
                <Text size="sm">
                  {suggestion.saved ? "Previously confirmed correction." : "Suggested by Anthropic."}
                  {" Check the amount and ingredient before confirming."}
                </Text>
              )}
              <TextInput
                label="Ingredient for the recipe’s original yield"
                description="Use an amount, unit if applicable, and ingredient name."
                maxLength={500}
                value={correctionText}
                disabled={busy || suggesting}
                onChange={(event) => setCorrectionText(event.currentTarget.value)}
              />
              <Group justify="space-between">
                {!suggesting && !suggestion && correction.display !== correction.original && (
                  <Button
                    variant="subtle"
                    disabled={busy}
                    onClick={async () => {
                      if (await onEdit({ action: "correct", id: correction.id, value: "" })) {
                        closeCorrection();
                      }
                    }}
                  >
                    Restore original
                  </Button>
                )}
                <Button type="submit" disabled={suggesting || !correctionText.trim()} loading={busy}>
                  {suggestion ? "Confirm correction" : "Save correction"}
                </Button>
              </Group>
            </Stack>
          </form>
        )}
      </Modal>
    </Stack>
  );
};
