import { expect, test } from "vitest";
import { HELP, searchHelp } from "./help";

test("an empty search shows every topic", () => {
  expect(searchHelp("  ")).toEqual(HELP);
});

test("a search keeps the questions with every word, in any case", () => {
  expect(searchHelp("Change PASSWORD").flatMap((t) => t.questions.map((x) => x.q))).toEqual(["How do I change my password?"]);
  expect(searchHelp("zebra")).toEqual([]);
});
