# Movie posters

Poster images for the seeded movies (portrait, cropped to 2:3, max 600 px wide).
Each seeded movie loads `/posters/<slug>.jpg`:

| Movie | File name |
|---|---|
| Disco | `disco.jpg` |
| Hail Mary | `hail-mary.jpg` |
| Mayan | `mayan.jpg` |
| Padayaatra | `padayaatra.jpg` |
| Many Many Happy Returns | `many-many-happy-returns.jpg` |
| Cosmic Samson | `cosmic-samson.jpg` |
| Prempatta | `prempatta.jpg` |

If a file is missing, the app draws a generated poster from the title, so
nothing breaks. For shows created in Admin you can also paste any image URL.

Rebuild the frontend after adding or changing files: `docker compose up --build`.
