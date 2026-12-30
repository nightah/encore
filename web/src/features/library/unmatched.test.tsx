import { screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { HttpResponse, http } from "msw";
import { describe, expect, it } from "vitest";

import type { MatchResult, UnmatchedPage } from "@api/generated/model";
import { getDb } from "@mocks/handlers";
import { server } from "@test/server";
import { failWith, recordRequests, renderApp } from "@test/utils";

/** Holds back one endpoint's responses until `release` is called, so a test sees the page while they are in flight. */
function holdBack(method: "get" | "post", path: string, respond: () => Response | Promise<Response>) {
  let release: () => void = () => {};
  const held = new Promise<void>((resolve) => {
    release = resolve;
  });
  server.use(
    http[method](`*/api/v1${path}`, async () => {
      await held;
      return respond();
    }),
  );
  return () => release();
}

async function findSection() {
  return screen.findByRole("region", { name: "Phrases that didn't match" });
}

describe("Phrases that didn't match", () => {
  it("lists what went wrong for the library once it loads", async () => {
    const log = recordRequests();
    const release = holdBack("get", "/requests/unmatched", () =>
      HttpResponse.json({ items: getDb().unmatched, next_offset: null } satisfies UnmatchedPage),
    );
    renderApp("/library");

    const section = await findSection();
    expect(within(section).queryByText("“Hot Fuzzy”")).not.toBeInTheDocument();

    release();
    const fuzzy = (await within(section).findByText("“Hot Fuzzy”")).closest("li") as HTMLElement;
    expect(within(fuzzy).getByText(/^3 times · .+ · Lounge ·/)).toBeInTheDocument();
    expect(within(fuzzy).getByText("No match")).toBeInTheDocument();
    expect(within(fuzzy).getByRole("link", { name: "View request" })).toHaveAttribute("href", "/request-log?id=9001");

    const office = within(section).getByText("“the office”").closest("li") as HTMLElement;
    expect(within(office).getByText(/^2 times/)).toBeInTheDocument();
    for (const reason of ["Not understood", "Low confidence", "Gave up asking"]) {
      expect(within(office).getByText(reason)).toBeInTheDocument();
    }

    // Alexa sent no words for a fallback outside a question: it can be dismissed but not aliased.
    const wordless = within(section).getByText("Words Alexa didn't send").closest("li") as HTMLElement;
    expect(wordless).toHaveTextContent(/^Words Alexa didn't send1 time · [^·]+ · View request/);
    expect(within(wordless).queryByRole("button", { name: /alias/ })).not.toBeInTheDocument();
    expect(within(wordless).getByRole("button", { name: "Dismiss" })).toBeInTheDocument();

    expect(log.find((r) => r.path.startsWith("/requests/unmatched"))?.path).toBe(
      "/requests/unmatched?library_id=3&limit=20&offset=0",
    );
  });

  it("adds a phrase as an alias for the match tester's top result, then drops it from the list", async () => {
    const user = userEvent.setup();
    const log = recordRequests();
    renderApp("/library");
    const section = await findSection();

    let answer: (result: MatchResult) => void = () => {};
    server.use(
      http.post(
        "*/api/v1/match",
        () =>
          new Promise<Response>((resolve) => {
            answer = (result) => resolve(HttpResponse.json(result));
          }),
      ),
    );

    await user.click(await within(section).findByRole("button", { name: "Add as alias for… “Hot Fuzzy”" }));
    expect(within(section).queryByRole("button", { name: "Save alias" })).not.toBeInTheDocument();
    await waitFor(() =>
      expect(log.find((r) => r.path === "/match")?.body).toEqual({ library_id: 3, query: "Hot Fuzzy" }),
    );

    answer({
      candidates: [
        {
          breakdown: { alias: "", boost: 0, jaro_winkler: 0.9, osa: 0.8, phonetic: 1, token_set: 0.5 },
          kind: "movie",
          media_id: 733,
          score: 0.55,
          title: "Hot Fuzz",
          year: 2007,
        },
        {
          breakdown: { alias: "", boost: 0, jaro_winkler: 0.5, osa: 0.4, phonetic: 0, token_set: 0.3 },
          kind: "unknown",
          media_id: 9,
          score: 0.3,
          title: "Not aliasable",
          year: 0,
        },
      ],
      decision: "not_found",
      margin: 0.25,
      normalized: "hot fuzzy",
    });

    const picker = await within(section).findByRole("combobox", { name: "Make “Hot Fuzzy” an alias for" });
    expect(picker).toHaveDisplayValue("Hot Fuzz (2007)");
    expect(within(picker).getAllByRole("option")).toHaveLength(1);

    await user.click(within(section).getByRole("button", { name: "Save alias" }));

    await waitFor(() => expect(within(section).queryByText("“Hot Fuzzy”")).not.toBeInTheDocument());
    expect(log.find((r) => r.method === "POST" && r.path === "/aliases")?.body).toEqual({
      alias: "hot fuzzy",
      kind: "movie",
      library_id: 3,
      media_id: 733,
    });
    expect(log.find((r) => r.path === "/requests/unmatched/dismiss")?.body).toEqual({
      library_id: 3,
      phrase: "hot fuzzy",
    });
  });

  it("aliases another candidate when one is picked", async () => {
    const user = userEvent.setup();
    const log = recordRequests();
    renderApp("/library");
    const section = await findSection();

    await user.click(await within(section).findByRole("button", { name: "Add as alias for… “the office”" }));
    const picker = await within(section).findByRole("combobox", { name: "Make “the office” an alias for" });
    expect(picker).toHaveDisplayValue("The Office (US) (2005)");

    await user.selectOptions(picker, "The Office (UK) (2001)");
    await user.click(within(section).getByRole("button", { name: "Save alias" }));

    await waitFor(() => expect(within(section).queryByText("“the office”")).not.toBeInTheDocument());
    expect(log.find((r) => r.method === "POST" && r.path === "/aliases")?.body).toEqual({
      alias: "the office",
      kind: "tvshow",
      library_id: 3,
      media_id: 74,
    });
  });

  it("keeps the picker open when saving the alias fails", async () => {
    const user = userEvent.setup();
    const log = recordRequests();
    failWith("post", "/aliases", 500, "The database is locked.");
    renderApp("/library");
    const section = await findSection();

    await user.click(await within(section).findByRole("button", { name: "Add as alias for… “Hot Fuzzy”" }));
    await user.click(await within(section).findByRole("button", { name: "Save alias" }));

    expect((await screen.findAllByText("The database is locked.")).length).toBeGreaterThan(0);
    expect(within(section).getByRole("button", { name: "Save alias" })).toBeInTheDocument();
    expect(log.some((r) => r.path === "/requests/unmatched/dismiss")).toBe(false);
  });

  it("only dismisses again when the alias was saved but the dismissal failed", async () => {
    const user = userEvent.setup();
    const log = recordRequests();
    server.use(
      http.post(
        "*/api/v1/requests/unmatched/dismiss",
        () => HttpResponse.json({ detail: "The database is locked.", status: 500 }, { status: 500 }),
        { once: true },
      ),
    );
    renderApp("/library");
    const section = await findSection();

    await user.click(await within(section).findByRole("button", { name: "Add as alias for… “Hot Fuzzy”" }));
    await user.click(await within(section).findByRole("button", { name: "Save alias" }));
    expect((await screen.findAllByText("The database is locked.")).length).toBeGreaterThan(0);

    await user.click(within(section).getByRole("button", { name: "Save alias" }));

    await waitFor(() => expect(within(section).queryByText("“Hot Fuzzy”")).not.toBeInTheDocument());
    expect(log.filter((r) => r.method === "POST" && r.path === "/aliases")).toHaveLength(1);
  });

  it("says when nothing in the library comes close, and closes on cancel", async () => {
    const user = userEvent.setup();
    server.use(
      http.post("*/api/v1/match", () =>
        HttpResponse.json({ candidates: [], decision: "not_found", margin: 0, normalized: "hot fuzzy" }),
      ),
    );
    renderApp("/library");
    const section = await findSection();

    await user.click(await within(section).findByRole("button", { name: "Add as alias for… “Hot Fuzzy”" }));
    expect(
      await within(section).findByText("Nothing in this library comes close, so there's no title to alias it to."),
    ).toBeInTheDocument();
    expect(within(section).queryByRole("button", { name: "Save alias" })).not.toBeInTheDocument();

    await user.click(within(section).getByRole("button", { name: "Cancel" }));
    expect(within(section).queryByText(/Nothing in this library comes close/)).not.toBeInTheDocument();
    expect(within(section).getByRole("button", { name: "Add as alias for… “Hot Fuzzy”" })).toBeInTheDocument();
  });

  it("shows a match tester failure in the picker", async () => {
    const user = userEvent.setup();
    failWith("post", "/match", 503, "The library index is still loading.");
    renderApp("/library");
    const section = await findSection();

    await user.click(await within(section).findByRole("button", { name: "Add as alias for… “Hot Fuzzy”" }));
    expect(await within(section).findByRole("alert")).toHaveTextContent("The library index is still loading.");
  });

  it("dismisses a phrase", async () => {
    const user = userEvent.setup();
    const log = recordRequests();
    renderApp("/library");
    const section = await findSection();

    await user.click(await within(section).findByRole("button", { name: "Dismiss “the office”" }));

    await waitFor(() => expect(within(section).queryByText("“the office”")).not.toBeInTheDocument());
    expect(within(section).getByText("“Hot Fuzzy”")).toBeInTheDocument();
    expect(log.find((r) => r.path === "/requests/unmatched/dismiss")?.body).toEqual({
      library_id: 3,
      phrase: "the office",
    });
  });

  it("says when nothing went wrong", async () => {
    server.use(http.get("*/api/v1/requests/unmatched", () => HttpResponse.json({ items: [], next_offset: null })));
    renderApp("/library");
    const section = await findSection();
    expect(await within(section).findByText("Nothing has gone wrong lately.")).toBeInTheDocument();
  });

  it("loads more phrases a page at a time", async () => {
    const user = userEvent.setup();
    const [first, second] = getDb().unmatched;
    server.use(
      http.get("*/api/v1/requests/unmatched", ({ request }) =>
        HttpResponse.json(
          new URL(request.url).searchParams.get("offset") === "20"
            ? { items: [second], next_offset: null }
            : { items: [first], next_offset: 20 },
        ),
      ),
    );
    renderApp("/library");
    const section = await findSection();

    await user.click(await within(section).findByRole("button", { name: "Show more" }));
    expect(await within(section).findByText("“the office”")).toBeInTheDocument();
    expect(within(section).getByText("“Hot Fuzzy”")).toBeInTheDocument();
    expect(within(section).queryByRole("button", { name: "Show more" })).not.toBeInTheDocument();
  });

  it("lists a phrase once when the next page repeats it, trimming the words heard", async () => {
    const user = userEvent.setup();
    const log = recordRequests();
    const [first, second] = getDb().unmatched;
    const spaced = { ...second, heard: "  the office " };
    server.use(
      http.get("*/api/v1/requests/unmatched", ({ request }) =>
        HttpResponse.json(
          new URL(request.url).searchParams.get("offset") === "20"
            ? { items: [first, spaced], next_offset: null }
            : { items: [first], next_offset: 20 },
        ),
      ),
    );
    renderApp("/library");
    const section = await findSection();

    await user.click(await within(section).findByRole("button", { name: "Show more" }));
    expect(await within(section).findByText("“the office”")).toBeInTheDocument();
    expect(within(section).getAllByText("“Hot Fuzzy”")).toHaveLength(1);

    await user.click(within(section).getByRole("button", { name: "Add as alias for… “the office”" }));
    await waitFor(() =>
      expect(log.find((r) => r.method === "POST" && r.path === "/match")?.body).toMatchObject({
        query: "the office",
      }),
    );
  });

  it("shows a failure to load with a retry", async () => {
    failWith("get", "/requests/unmatched", 500, "The request log is unavailable.");
    renderApp("/library");
    const section = await findSection();
    expect(await within(section).findByText("The request log is unavailable.")).toBeInTheDocument();

    server.use(http.get("*/api/v1/requests/unmatched", () => HttpResponse.json({ items: [], next_offset: null })));
    await userEvent.setup().click(within(section).getByRole("button", { name: "Try again" }));
    expect(await within(section).findByText("Nothing has gone wrong lately.")).toBeInTheDocument();
  });
});
