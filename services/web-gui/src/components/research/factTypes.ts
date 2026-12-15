import type { FactType, FactUse, ResearchFact } from "../../api/client";

/** The names the table and the forms give each kind of fact. */
export const FACT_TYPE_NAMES: Record<FactType, string> = {
  fact: "Sự thật",
  hypothesis: "Giả thuyết",
  unknown: "Chưa biết",
  misconception: "Ngộ nhận phổ biến",
};

/** The names the table and the forms give what a fact does in the story. */
export const FACT_USE_NAMES: Record<FactUse, string> = {
  explain: "Giải thích",
  case: "Chuyện có thật",
  everyday: "Ví dụ đời thường",
  surprising_number: "Con số bất ngờ",
  analogy: "Ẩn dụ",
};

/** Said under the use field of the forms. */
export const FACT_USE_HINT =
  "Chuyện có thật, ví dụ đời thường, con số bất ngờ và ẩn dụ giúp các bước sau kể thành chuyện thay vì giải thích.";

/** A fact's use; a fact read before the field existed explains. */
export function usageOf(fact: ResearchFact): FactUse {
  return fact.use ?? "explain";
}
