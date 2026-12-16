-- The webhook a provider creates with the consent (Discord's webhook.incoming), as
-- JSON, encrypted like the tokens. NULL for a service that creates none.
ALTER TABLE connections ADD COLUMN webhook text;
