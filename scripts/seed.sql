-- Demo data for local development. It REPLACES everything in the database, so only run it
-- against a local development database (make seed does).
--
-- The IDs are deterministic because the identity counters are reset: users 1-7 are inserted in
-- the order below, and so are the updates and comments the later statements refer to.

TRUNCATE comments, likes, followers, aspiration_updates, administrators, users RESTART IDENTITY CASCADE;

INSERT INTO users (email, username, display_name, bio, bio_link, life_aspirations, things_i_like_to_do)
VALUES ('ada@example.com', 'ada', 'Ada Lovelace',
        'Learning in public, one small step at a time.', 'https://example.com/ada',
        E'Run a marathon.\nPublish an open-source Go library.\nLearn to play the piano.',
        E'Trail running\nSketching\nBaking sourdough'),
       ('grace@example.com', 'grace', 'Grace Hopper',
        'Systems engineer. Always debugging something.', NULL,
        E'Sail across a lake.\nMentor five junior engineers.',
        E'Sailing\nBoard games\nCoffee roasting'),
       ('linus@example.com', 'linus', 'Linus Tran',
        'Part-time carpenter, full-time curious.', 'https://example.com/linus',
        E'Build a tiny house.\nLearn Portuguese.', E'Woodworking\nCycling'),
       ('maria@example.com', 'maria', 'Maria Santos',
        'Writing a novel before I turn 30.', NULL,
        E'Finish my first novel.\nVisit every national park.', E'Reading\nHiking\nJournaling'),
       ('kenji@example.com', 'kenji', 'Kenji Mori',
        'Photographer in training.', 'https://example.com/kenji',
        E'Hold a photo exhibition.', E'Photography\nRamen tours'),
       ('amara@example.com', 'amara', 'Amara Okafor',
        'Data nerd. Aspiring marathon swimmer.', NULL,
        E'Swim across the bay.\nTeach a data class.', E'Swimming\nChess');

INSERT INTO users (email, username, display_name, is_banned)
VALUES ('spam@example.com', 'spammer', 'Spam Bot', true);

INSERT INTO administrators (email, username) VALUES ('ada@example.com', 'ada');

-- Updates, oldest first so that the IDs follow the story. minutes_ago spreads them over time.
WITH data(author, minutes_ago, content) AS (VALUES
    ('ada', 20000, 'Signed up for my first 10k race in April. Scared and excited!'),
    ('grace', 18000, 'Took the sailboat out for the first time this season. The wind was perfect.'),
    ('ada', 15000, 'Week 2 of the training plan done. Legs hurt, spirits high.'),
    ('linus', 12000, 'Finished the frame for the tiny house. Next up: the roof trusses.'),
    ('maria', 9000, 'Chapter 7 is finally written. 38,000 words so far.'),
    ('ada', 7000, 'Ran 8 km without stopping today. Two months ago I could barely do 3.'),
    ('kenji', 6000, 'Spent the weekend shooting street photography. Three keepers out of 400 frames.'),
    ('grace', 4000, 'Mentored my third junior engineer this month. Seeing them ship their first feature was the best part of my week.'),
    ('spammer', 3500, 'Buy cheap watches at my totally legitimate website.'),
    ('amara', 3000, 'First open-water swim of the year. The bay is cold, but I made it to the buoy and back!'),
    ('ada', 2500, 'Pushed a small Go library to GitHub. Documentation took longer than the code.'),
    ('linus', 1500, 'Portuguese lesson 12: I ordered coffee without switching to English. Small win!'),
    ('maria', 900, 'Rewrote the opening paragraph four times. I think the fourth one works.'),
    ('ada', 600, 'Finished my first 10k in 58 minutes. I cried at the finish line.'),
    ('kenji', 300, 'Booked a small gallery for a one-night exhibition in June. Now I need 20 prints worth showing.'),
    ('amara', 120, 'Signed up to teach a free data-literacy class at the library.'),
    ('ada', 45, 'Rest day. Planning the next goal: a half marathon in the autumn.')
)
INSERT INTO aspiration_updates (user_id, content, created_at)
SELECT u.id, d.content, now() - make_interval(mins => d.minutes_ago)
FROM data d
         JOIN users u ON u.username = d.author
ORDER BY d.minutes_ago DESC;

-- Cheers: a repeatable pattern, never on your own update and never from the banned user.
INSERT INTO likes (user_id, update_id)
SELECT u.id, au.id
FROM users u
         JOIN aspiration_updates au ON au.user_id <> u.id
WHERE u.is_banned IS NOT TRUE
  AND (u.id * 7 + au.id * 3) % 5 < 2;

INSERT INTO followers (follower_id, followed_id)
SELECT f.id, t.id
FROM users f
         JOIN users t ON t.id <> f.id
WHERE f.is_banned IS NOT TRUE
  AND t.is_banned IS NOT TRUE
  AND (f.id + t.id * 2) % 3 <> 0;

-- A comment thread on update 14 (Ada's first 10k), with replies and one from the banned user.
INSERT INTO comments (update_id, user_id, parent_id, content, created_at)
VALUES (14, 2, NULL, 'Congratulations, Ada! 58 minutes is a great first time.', now() - interval '540 minutes'),
       (14, 3, 1, 'Seconded. Crying at the finish line is mandatory.', now() - interval '500 minutes'),
       (14, 1, 2, 'Thank you both! I could not have done it without the training plan.', now() - interval '480 minutes'),
       (14, 4, NULL, 'Which plan did you follow? I want to start running too.', now() - interval '300 minutes'),
       (14, 1, 4, 'A free 8-week beginner plan. I will send you the link!', now() - interval '280 minutes'),
       (14, 7, NULL, 'Visit my website for cheap watches!', now() - interval '200 minutes'),
       (1, 2, NULL, 'You will do great. Which race is it?', now() - interval '19000 minutes');
