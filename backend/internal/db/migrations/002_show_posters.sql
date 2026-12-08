-- Optional poster image for a show: an absolute http(s) URL or a path served
-- by the frontend (e.g. /posters/thudarum.jpg). NULL means the UI draws a
-- generated poster from the title.
ALTER TABLE shows
    ADD COLUMN poster_url TEXT CHECK (poster_url IS NULL OR length(poster_url) <= 1000);
