-- A profile photo per account, shown in the navbar in place of the initial.
-- Stored in the blob store like performer images, so the existing blob cleanup
-- (which refuses to delete a checksum still referenced by a foreign key) keeps
-- it safe. NULL means no photo.
ALTER TABLE `users` ADD COLUMN `image_blob` varchar(255) REFERENCES `blobs`(`checksum`);
