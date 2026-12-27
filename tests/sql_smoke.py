"""Execute the actual migration/repository SQL against SQLite, without Go runtime."""
import pathlib, re, sqlite3
ROOT = pathlib.Path(__file__).resolve().parents[1]
def queries(path):
    return re.findall(r'`([^`]+)`', (ROOT / path).read_text())
migrate = next(p for p in (ROOT / "backend/internal/database").glob("*.go") if "func Migrate" in p.read_text())
sql = re.findall(r'`([^`]+)`', migrate.read_text())
schema = [s for s in sql if s.strip().startswith("CREATE") and "idx_matches_user_pet" not in s and "idx_account_photos_kind" not in s]
reconnect = [s for s in sql if s.strip().startswith(("INSERT", "UPDATE"))]
unique = next(s for s in sql if "CREATE UNIQUE INDEX" in s)
def run_migration(db):
    for q in schema: db.execute(q)
    for table, field, decl in [
        ("pets", "details", "TEXT NOT NULL DEFAULT '{}'"),
        ("accounts", "profile_details", "TEXT NOT NULL DEFAULT '{}'"),
        ("account_photos", "kind", "TEXT NOT NULL DEFAULT 'avatar'"),
        ("adoption_requests", "mode", "TEXT NOT NULL DEFAULT ''")]:
        if field not in [r[1] for r in db.execute(f"PRAGMA table_info({table})")]:
            db.execute(f"ALTER TABLE {table} ADD COLUMN {field} {decl}")
    db.execute(unique)
    for q in reconnect: db.execute(q)
    db.commit()

db=sqlite3.connect(":memory:")
db.execute("PRAGMA foreign_keys=ON")
for q in schema:db.execute(q)
for mail,role,name in [("s@demo","shelter","Owner"),("u@demo","user","User"),("v@demo","user","Other")]:
    db.execute("INSERT INTO accounts(email,password_hash,role,display_name) VALUES(?,?,?,?)",(mail,"test",role,name))
for mode,name in [("open","Kitten"),("strict","Dog"),("strict","Cat"),("open","Puppy")]:
    db.execute("INSERT INTO pets(owner_id,name,type,adoption_mode) VALUES(1,?,'cat',?)",(name,mode))
# Existing database from the previous release.
db.execute("INSERT INTO swipes(user_id,pet_id,is_like) VALUES(2,1,1),(2,2,1)")
db.execute("INSERT INTO adoption_requests(user_id,pet_id,status) VALUES(2,3,'approved')")
run_migration(db);run_migration(db)
assert db.execute("SELECT pet_id,mode FROM adoption_requests ORDER BY pet_id").fetchall()==[(1,'open'),(2,'strict'),(3,'strict')]
assert db.execute("SELECT pet_id FROM matches ORDER BY pet_id").fetchall()==[(1,),(3,)]
r=queries("backend/internal/repository/adoption.go")
def q(prefix): return next(s for s in r if s.startswith(prefix))
create_swipe=q("INSERT INTO swipes")
apply=q("INSERT OR IGNORE INTO adoption_requests")
match=q("INSERT INTO matches")
listing=q("SELECT ar.id,ar.user_id")
# New open request, repeat, and automatic chat.
for _ in range(2):
    db.execute(create_swipe,(2,4))
    db.execute(apply,(2,4,"test","open"))
    if not db.execute("SELECT id FROM matches WHERE user_id=2 AND pet_id=4").fetchone():db.execute(match,(2,4))
assert db.execute("SELECT COUNT(*) FROM adoption_requests WHERE pet_id=4").fetchone()==(1,)
assert db.execute("SELECT COUNT(*) FROM matches WHERE pet_id=4").fetchone()==(1,)
incoming={x[2]:x for x in db.execute(listing,(1,1))}
outgoing={x[2]:x for x in db.execute(listing,(2,2))}
assert incoming==outgoing and incoming[2][-1]==0 and incoming[4][-1]>0
# Config mode changes cannot affect the saved application snapshot.
db.execute("UPDATE pets SET adoption_mode='open' WHERE id=2")
db.execute(apply,(2,2,"reapply","open"))
run_migration(db)
assert db.execute("SELECT mode FROM adoption_requests WHERE pet_id=2").fetchone()==("strict",)
assert db.execute("SELECT id FROM matches WHERE pet_id=2").fetchone() is None
# Actual approval SQL, and decline/access filter.
rid=incoming[2][0]
ownership=next(s for s in r if s.startswith("SELECT ar.user_id,ar.pet_id") and "ar.id=? AND p.owner_id=?" in s)
assert db.execute(ownership,(rid,3)).fetchone() is None
assert db.execute(ownership,(rid,1)).fetchone()[3]=="strict"
db.execute(match,(2,2))
db.execute(q("UPDATE adoption_requests SET status=?"),("approved",rid))
mid=db.execute("SELECT id FROM matches WHERE pet_id=2").fetchone()[0]
assert {x[2]:x for x in db.execute(listing,(2,2))}[2][-1]==mid
access=next(s for s in queries("backend/internal/repository/message.go") if s.startswith("SELECT m.user_id"))
assert db.execute(access,(mid,)).fetchone()==(2,1)
db.execute(q("UPDATE adoption_requests SET status=?"),("declined",rid))
assert db.execute(access,(mid,)).fetchone() is None
assert {x[2]:x for x in db.execute(listing,(1,1))}[2][-1]==0
# Competing applicant is declined when the pet is adopted.
db.execute(apply,(3,4,"other","open"));db.execute(match,(3,4))
winner=incoming[4][0]
db.execute(q("UPDATE adoption_requests SET status=?"),("adopted",winner))
db.execute(q("UPDATE pets SET status='adopted'"),(4,))
db.execute(q("UPDATE adoption_requests SET status='declined'"),(4,winner))
assert db.execute("SELECT status FROM adoption_requests WHERE pet_id=4 ORDER BY user_id").fetchall()==[("adopted",),("declined",)]
assert db.execute("SELECT status FROM pets WHERE id=4").fetchone()==("adopted",)

# Direct chat may recover a lost match for an open application. The SQL lookup
# must authorize both parties and refuse a different account.
lookup=next(s for s in r if s.startswith("SELECT ar.user_id,ar.pet_id") and "(ar.user_id=? OR p.owner_id=?)" in s)
open_id=incoming[1][0]
db.execute("DELETE FROM matches WHERE user_id=2 AND pet_id=1")
for uid in (1,2):
    row=db.execute(lookup,(open_id,uid,uid)).fetchone()
    assert row==(2,1,1,"open","new")
assert db.execute(lookup,(open_id,3,3)).fetchone() is None
ensure=q("SELECT id FROM matches")
for _ in range(2):
    if not db.execute(ensure,(2,1)).fetchone():db.execute(match,(2,1))
assert db.execute("SELECT COUNT(*) FROM matches WHERE pet_id=1 AND user_id=2").fetchone()==(1,)
# A stale match cannot bypass strict approval for a different user.
db.execute(apply,(3,3,"","strict"));db.execute(match,(3,3))
strict_id=db.execute("SELECT id FROM adoption_requests WHERE user_id=3 AND pet_id=3").fetchone()[0]
strict_mid=db.execute("SELECT id FROM matches WHERE user_id=3 AND pet_id=3").fetchone()[0]
assert db.execute(lookup,(strict_id,3,3)).fetchone()==(3,3,1,"strict","new")
assert db.execute(access,(strict_mid,)).fetchone() is None
assert {x[0]:x for x in db.execute(listing,(3,3))}[strict_id][-1]==0
# Explicitly saved historical approval is migrated.
db.execute("INSERT INTO owner_swipes(owner_id,user_id,pet_id,is_like) VALUES(1,3,3,1)")
run_migration(db)
assert db.execute(lookup,(strict_id,3,3)).fetchone()==(3,3,1,"strict","approved")
assert db.execute(access,(strict_mid,)).fetchone()==(3,1)
print("PASS: schema, migration, direct chat lookup for both parties, missing match recovery, strict stale-match protection and approval")

# 3.4: avatar joins and detail persistence use existing schema.
import json
profile='backend/internal/repository/profile_details.go'
avatar='backend/internal/repository/avatar.go'
lookup_account=next(s for s in queries('backend/internal/repository/account.go') if s.startswith('id, email'))
db.execute(next(s for s in queries(profile) if s.startswith('UPDATE accounts SET profile_details=')),(json.dumps({'occupation':'Student','housing':'Flat','private_notes':'private'}),2))
aq=queries(avatar)
insert_avatar=next(s for s in aq if s.startswith('INSERT INTO account_photos'))
unset_avatar=next(s for s in aq if s.startswith('UPDATE account_photos'))
db.execute(insert_avatar,(2,'/uploads/old.jpg'))
db.execute(unset_avatar,(2,))
db.execute(insert_avatar,(2,'/uploads/new.png'))
got=db.execute('SELECT '+lookup_account+' FROM accounts WHERE id=?',(2,)).fetchone()
assert got[-2]=='/uploads/new.png' and json.loads(got[-1])['private_notes']=='private'
updated_listing=db.execute(listing,(1,1)).fetchall()
assert updated_listing[0][-3] in ('','/uploads/new.png')
assert any(row[-3]=='/uploads/new.png' for row in updated_listing)
pet_update=next(s for s in queries('backend/internal/repository/pet.go') if s.startswith('UPDATE pets SET name='))
details=json.dumps({'coat':'Short','toilet':'Litter box','special_care':'Regular checks'})
args=('Updated','cat','Mixed',1,'Description','open',details,1)
assert db.execute(pet_update,(*args,3)).rowcount==0
assert db.execute(pet_update,(*args,1)).rowcount==1
assert db.execute('SELECT name,details FROM pets WHERE id=1').fetchone()==('Updated',details)
assert db.execute('SELECT mode FROM adoption_requests WHERE pet_id=1 AND user_id=2').fetchone()==('open',)
print('PASS: avatar lookup and request joins, profile and pet JSON, owner-only edit SQL')
fill=next(s for s in queries('backend/internal/repository/pet.go') if s.startswith('UPDATE pets SET details=json_patch'))
db.execute(fill,(json.dumps({'coat':'Demo coat','toilet':'Demo toilet','new_field':'demo'}),1))
merged=json.loads(db.execute('SELECT details FROM pets WHERE id=1').fetchone()[0])
assert merged['coat']=='Short' and merged['toilet']=='Litter box' and merged['new_field']=='demo'
print('PASS: demo backfill retains previously saved details')
gallery_queries=queries('backend/internal/repository/gallery.go')
gallery_insert=next(q for q in gallery_queries if q.startswith("INSERT INTO account_photos"))
gallery_list=next(q for q in gallery_queries if q.startswith("SELECT id,url"))
gallery_remove=next(q for q in gallery_queries if q.startswith("UPDATE account_photos"))
gid=db.execute(gallery_insert,(2,'/uploads/gallery.png')).lastrowid
assert db.execute(gallery_list,(2,)).fetchall()==[(gid,'/uploads/gallery.png')]
assert db.execute('SELECT '+lookup_account+' FROM accounts WHERE id=?',(2,)).fetchone()[-2]=='/uploads/new.png'
assert db.execute(gallery_remove,(gid,3)).rowcount==0
assert db.execute(gallery_remove,(gid,2)).rowcount==1
assert db.execute(gallery_list,(2,)).fetchall()==[]
old_location='\u0422\u0443\u043b\u0430'
db.execute("UPDATE pets SET details=json_set(details,'$.location',?) WHERE id=1",(old_location,))
migration_city=next(q for q in queries('backend/internal/repository/pet.go') if q.startswith("UPDATE pets SET details=json_set"))
db.execute(migration_city,('Москва',1,old_location))
assert db.execute("SELECT json_extract(details,'$.location') FROM pets WHERE id=1").fetchone()==('Москва',)
db.execute(migration_city,('Казань',1,old_location))
assert db.execute("SELECT json_extract(details,'$.location') FROM pets WHERE id=1").fetchone()==('Москва',)
print('PASS: gallery isolation, deletion authorization, legacy demo city migration preserves edited cities')
