-- Acknowledgments from servers predating generations remain valid for those servers.
ALTER TABLE sync_checkpoints ADD COLUMN generation TEXT NOT NULL DEFAULT '';
