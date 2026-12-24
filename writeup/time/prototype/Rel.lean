-- a relation: give it two things, and it says whether they are related
def Relation' (α β : Type) := α → β → Prop

-- a function is a relation where each input has exactly one output
def Functional (R : Relation' α β) : Prop := ∀ x, ∃ y, R x y ∧ ∀ z, R x z → z = y

theorem function_is (f : α → β) : Functional (fun x y => f x = y) :=
  fun x => ⟨f x, rfl, fun _ h => h.symm⟩

structure Handle where
  input : String
  function : String
  output : String
deriving DecidableEq

-- what is recorded says how things are related, for each function
def Did (rec : List Handle) (f : String) : Relation' String String := fun x y => ⟨x, f, y⟩ ∈ rec

def rec : List Handle := [⟨"mark", "h", "letter h"⟩, ⟨"view", "human", "stroke 1"⟩, ⟨"view", "human", "stroke 2"⟩]
example : Did rec "h" "mark" "letter h" := by simp [Did, rec]
-- the same person, shown the same view, did two different things: no function does that
example : ¬ Functional (Did rec "human") := by
  intro h; obtain ⟨y, _, u⟩ := h "view"
  have a := u "stroke 1" (by simp [Did, rec]); have b := u "stroke 2" (by simp [Did, rec])
  rw [← a] at b; exact absurd b (by decide)

-- walking back: related in one step, or through something in between
inductive From (rec : List Handle) : Relation' String String
  | step : ⟨x, f, y⟩ ∈ rec → From rec y x
  | more : From rec z y → From rec y x → From rec z x

-- search: a handle with holes in it
def search (rec : List Handle) (i f o : Option String) :=
  rec.filter fun h => i.all (· == h.input) && f.all (· == h.function) && o.all (· == h.output)
#eval (search rec none (some "human") none).map (·.output)
#eval (search rec (some "mark") none none).map (·.output)
#eval (search rec none none (some "letter h")).map (·.input)
