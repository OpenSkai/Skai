abbrev Hash := String

-- everything a core can ask the loop to do
inductive Op
  | search   (query : String) (limit : Nat := 40)
  | mount    (h : Hash)
  | unmount  (h : Hash)
  | dispatch (function input : Hash)

-- what a core has in front of it. This is what "local" means.
structure State where
  mounted : List Hash

-- the rules. The only way to have `Allowed s op` is one of these.
inductive Allowed (s : State) : Op → Prop
  | search   : Allowed s (.search q n)
  | mount    : Allowed s (.mount h)
  | unmount  : h ∈ s.mounted → Allowed s (.unmount h)
  | dispatch : f ∈ s.mounted → x ∈ s.mounted → Allowed s (.dispatch f x)

-- what comes back is always one of these
inductive Result
  | ok      (output : Hash)
  | unknown (why : String)

-- a core emits something to run, or its answer
inductive Emit
  | run  (op : Op)
  | done (h : Hash)
abbrev Core := Hash → Emit

def before : State := ⟨["h", "erase"]⟩
def after  : State := ⟨["erase"]⟩        -- somebody else got to "h" first

example : Allowed before (.dispatch "erase" "h") := .dispatch (by decide) (by decide)
example : ¬ Allowed after (.dispatch "erase" "h") := by
  intro a; cases a with | dispatch _ hx => exact absurd hx (by decide)
example : Allowed after (.search "h") := .search
