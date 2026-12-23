-- Native provider profile formats: openrouter and nvidia-nim. Both speak
-- OpenAI's Chat Completions on the wire, but the distinct format strings carry
-- ARTEX-side native defaults (base URL, OpenRouter attribution headers and
-- sticky-session prompt caching, NIM quick-start model) and show up as
-- first-class providers in the UI. The idempotent schema re-applies this CHECK
-- at every startup; this migration records the feature version for databases
-- that already ran 0001..0029.
ALTER TABLE llm_profiles DROP CONSTRAINT IF EXISTS llm_profiles_format_check;
ALTER TABLE llm_profiles ADD CONSTRAINT llm_profiles_format_check
    CHECK (format IN ('openai','anthropic','openai-responses','ollama','bedrock-gateway','openrouter','nvidia-nim'));
