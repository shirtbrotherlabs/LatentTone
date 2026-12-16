-- Album playthrough → radio continuation.
-- user_radio_prefs.album_continue_radio: sticky default for the album page toggle.
-- listening_sessions.continue_radio: choice captured when an album session starts.
ALTER TABLE user_radio_prefs
  ADD COLUMN album_continue_radio INTEGER NOT NULL DEFAULT 0 AFTER jitter_alpha;

ALTER TABLE listening_sessions
  ADD COLUMN continue_radio TINYINT NOT NULL DEFAULT 0 AFTER kind;
