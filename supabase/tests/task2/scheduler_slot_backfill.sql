-- Seed the scalar representation from before the scheduler-slot migration.
INSERT INTO public.gameplay_state_parts(game_id,section,member,manifest,payload)
VALUES(9100,'native_source_turn','',false,'{"stage":"ready","scheduler":{"meta":17,"slots":[null,{"big":1}]}}');
