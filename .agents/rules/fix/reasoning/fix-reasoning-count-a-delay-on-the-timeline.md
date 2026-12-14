---
trigger: glob
globs: "back/**, services/**"
description: A delay stated in retries, polling intervals, steps or messages is read on a written timeline, never estimated
---

# RULE: A delay is counted on a written timeline

## Rule

Before writing a delay in retries, polling intervals, backoff steps, round trips or messages (in a question, a plan, a doc or a PR), write the timeline step by step ("t=0: the job fails; t=1 s: first retry; t=3 s: …") and read the count on it. Never derive it from a shortcut such as "one interval per step".

### Each write on the timeline sits where the code runs it

1. **Before claiming a change keeps a timing, or changes it, find where every write and every read of the clock or counter happens**: when the next poll is scheduled (before or after the call returns), when a retry counter is incremented (before or after the attempt), when a timeout starts.
2. **Never place a write from what it is for**: "the deadline is set when the job is created" is a guess until the line that sets it is read.
3. **Write the count for each placement the code holds** and compare it with the tests that pin the timing before saying "nothing changes".

### A test constant of time adds the time its helpers already moved

1. **Before writing a test constant meant to land just short of a deadline (or just past it)**, list every step the helpers of the test advance the fake clock by before it.
2. **Write the sum in the comment of the constant**: "100 ms then 1 850 ms make 1 950 ms, short of 2 s", never the constant alone.

## Example

- ❌ **Before (wrong)**: "with 3 retries and a 1 s backoff doubling each time, a failed reaction gives up after 3 s".
- ✅ **After (right)**: timeline written: attempt at t=0, retry 1 at t=1 s, retry 2 at t=3 s, retry 3 at t=7 s, given up after its failure → "about 7 s plus the time of the four attempts".
- ❌ **Before (wrong)**: "a trigger polled every 60 s starts its workflow within 60 s".
- ✅ **After (right)**: an event arriving just after a poll starts can miss that poll (up to its 10 s timeout), wait the 60 s interval scheduled after it returns, and take up to 10 s for the next poll to observe it → "nearly 80 s at worst".
