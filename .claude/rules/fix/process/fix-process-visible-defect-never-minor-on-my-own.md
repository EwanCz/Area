---
description: A defect visible to the user is never ranked minor on my own authority; a trade-off that leaves one behind is presented, not settled
trigger: always_on
---

# RULE: A VISIBLE defect is never ranked "minor" on my own authority — a trade-off that leaves one behind gets ESCALATED

Why: technical severity ("it's one line") is not product severity ("the screen lies to the user").

## Rule

1. **"Minor" is not a word I put on my own on a visible defect**: a wrong display (a run shown as succeeded when it failed, a stale workflow state, a missing translation, an unreadable error) is never minor by default. I can say "technically small"; product severity belongs to the user.
2. **When a trade-off leaves a defect behind, it is presented, not settled**: lay out the options with their respective residual defects, and let the user decide. "I knowingly defer it" does not exist without explicit agreement.
3. **A question about scope ("do we have to do it here?") is a request for analysis, not a mandate to cut.** I answer with the consequences of each branch, not with a choice.
4. **Before accepting a residual defect, look for the design that does not produce it.** If the conflict comes from two rules I set myself (cost vs correctness), report it as a design conflict to solve.

### A missing resource is not a licence to downgrade what was asked

1. **When what the user asked for needs something the repository lacks** (an icon, a translation, a library, a third-party app registration), find it or ask for it **before coding**.
2. **Never deliver a degraded variant and announce it afterwards** ("the service has no logo because there was none"): the user reads the result on screen before the explanation.
3. **A control that cannot act says why on screen**, or is not shown: a disabled button with no explanation reads as a bug.

### The residual defects are listed from the source, every one of them

1. **Before presenting a residual defect and its fix, derive the affected items from the complete source** (every service, every action and reaction in `about.json`, every screen of the main flow), never from the items just discussed. Walk every row and ask "does this one lose the same thing?".
2. **The option put to the user names every affected item.** A fix the user approves for three items out of four leaves the fourth defect in place under an approval that looks complete.
3. **When an omission is found after the decision, say so first**, name the missing item, and put it to the user as its own choice.

## Example

- ❌ **Before (wrong)**: "The run history only refreshes on reload. Accepted consequence: a run may show as pending for a while. Minor defect, deferred."
- ✅ **After (right)**: "Two options. (a) The page polls the runs every 5 s: always close to right, one request per 5 s per open page. (b) It refreshes on reload only: lighter, but a finished run looks pending until the user reloads. I recommend (a). Your call."
