# Architectural questions

Each member owns one significant architectural question: a decision the product cannot be built without, inside the part of the product that member owns. They investigate it, compare the options, write the decision record that answers it, and explain it at the final review: the need, the alternatives, the evidence, the decision, the trade-offs and what was observed once it was built.

The decisions already taken are in [`docs/decisions/`](../decisions/): the back-end architecture (0001) and how the server is generated from the API description (0004).

| Member | Question | Why it matters | Answered by |
|---|---|---|---|
| Esteban | How does an event (a webhook received, a poll that found something new) become workflow runs, without repeating a reaction when a delivery or a job arrives twice? | Providers retry webhooks and a worker can crash after a job ran, so the same occurrence can arrive twice; a reaction that sends an email or posts a comment must not do it twice. The answer shapes the events table, the job types and what every connector must do. | A decision record on the workflow engine, before the MVP |
| Noah | Which job queue carries pending runs so that none is lost when a worker stops, and where does the scheduler run as a single instance? | Every run goes through the queue (ENG-ASYNC). The choice decides whether a run and its job can be written in one transaction, how many containers the stack has, and how the scheduler avoids queueing the same job twice. | A decision record on the job queue, before the MVP |
| Ewan | How does the product run on Kubernetes with several API replicas, while the scheduler, the database and the queue stay single and keep their data? | The API keeps no state and scales out; the scheduler must run once, and the database and the queue must survive a pod deletion (SYS-K8S). A wrong split loses data or queues every job twice. | A decision record on the cluster layout, before the final review |
| Tristan | How is an identity from the OpenID Connect provider linked to a local account, without letting someone take over an existing account? | Linking by email alone lets anyone who controls that email at the provider log into the matching local account. The rule decides what is stored for each user and how SEC-AUTH defends login. | A decision record on identity linking, before the final review |

Each record, once accepted, is linked from its row.
