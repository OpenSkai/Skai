-- One function's crossings: what it was given, how often its place had changed, what came out.
structure Crossing where
  y : String
  t : Nat
  z : String

def Functional (R : α → β → Prop) : Prop := ∀ a b c, R a b → R a c → b = c

def without (log : List Crossing) (y z : String) : Prop := ∃ c ∈ log, c.y = y ∧ c.z = z
def withT (log : List Crossing) (k : String × Nat) (z : String) : Prop := ∃ c ∈ log, (c.y, c.t) = k ∧ c.z = z

-- `open X`: nothing there, still nothing there, then X arrives
def opened : List Crossing := [⟨"X", 0, "not there"⟩, ⟨"X", 0, "not there"⟩, ⟨"X", 1, "a mark"⟩]

-- without time it is only a relation
example : ¬ Functional (without opened) := fun h => by
  have := h "X" "not there" "a mark" (by simp [without, opened]) (by simp [without, opened])
  exact absurd this (by decide)

-- with time it is a function
example : Functional (withT opened) := by
  intro k b c ⟨p, hp, kp, zp⟩ ⟨q, hq, kq, zq⟩
  simp [opened] at hp hq
  rcases hp with rfl | rfl | rfl <;> rcases hq with rfl | rfl | rfl <;> simp_all <;> (subst kp; simp at kq)

-- a person, shown the same page twice with nothing changed: still only a relation
def person : List Crossing := [⟨"page", 0, "stroke 1"⟩, ⟨"page", 0, "stroke 2"⟩]
example : ¬ Functional (withT person) := fun h => by
  have := h ("page", 0) "stroke 1" "stroke 2" (by simp [withT, person]) (by simp [withT, person])
  exact absurd this (by decide)
