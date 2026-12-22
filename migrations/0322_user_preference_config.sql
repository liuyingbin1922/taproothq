-- Candidate-owned job preferences are optional and separate from the professional
-- profile fields. NULL means the candidate has not saved a preference config.
ALTER TABLE public.user_profiles
    ADD COLUMN IF NOT EXISTS preference_config jsonb;

DO $$
BEGIN
    IF NOT EXISTS (
        SELECT 1
        FROM pg_constraint
        WHERE conrelid = 'public.user_profiles'::regclass
          AND conname = 'user_profiles_preference_config_object'
    ) THEN
        ALTER TABLE public.user_profiles
            ADD CONSTRAINT user_profiles_preference_config_object
            CHECK (preference_config IS NULL OR jsonb_typeof(preference_config) = 'object') NOT VALID;
    END IF;
END
$$;

ALTER TABLE public.user_profiles
    VALIDATE CONSTRAINT user_profiles_preference_config_object;
