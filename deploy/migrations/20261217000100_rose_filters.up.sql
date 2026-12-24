CREATE TABLE rose_filters(
 channel_id bigint NOT NULL REFERENCES channels(id) ON DELETE CASCADE,
 keyword text NOT NULL CHECK(length(keyword) BETWEEN 1 AND 64),
 response text NOT NULL CHECK(length(response)<=2048),
 source_id integer NOT NULL DEFAULT 0,
 media_id bigint NOT NULL DEFAULT 0,
 PRIMARY KEY(channel_id,keyword)
);
