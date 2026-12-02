-- Multi-seed radio: ordered seed track ids (JSON array). seed_track_id remains primary/first.
ALTER TABLE listening_sessions
  ADD COLUMN seed_track_ids JSON NULL AFTER seed_track_id;
