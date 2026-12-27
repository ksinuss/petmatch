"""Browser smoke test with a mock backend (not an API integration test).
Run with Python, playwright and Chromium installed.
"""
import json, pathlib, threading, functools, http.server, os
from playwright.sync_api import sync_playwright
from urllib.parse import urlsplit, parse_qs
ROOT=pathlib.Path(__file__).resolve().parents[1]/'frontend'
class Handler(http.server.SimpleHTTPRequestHandler):
    def log_message(self,*args): pass
server=http.server.ThreadingHTTPServer(('127.0.0.1',0),functools.partial(Handler,directory=str(ROOT)))
threading.Thread(target=server.serve_forever,daemon=True).start()
url=f'http://127.0.0.1:{server.server_port}'
pets=[dict(id=i,owner_id=2,owner_name='Приют «Добрые лапы»',name=n,type=t,breed=b,age=a,description='Любит игрушки и спокойную атмосферу. Ищет заботливый дом.',details={'sex':s,'age_months':3 if a==0 else 0,'activity':'low','size':'small','location':'Казань' if i==22 else 'Москва','vaccinated':'unknown','children':'yes'},adoption_mode=m,status='available',photos=[f'/assets/pets/demo{i:02}.jpg']) for i,n,t,b,a,s,m in [(1,'Рич','dog','Золотистый ретривер',1,'male','open'),(2,'Пятнашка','cat','Трёхцветная кошка',2,'female','strict'),(16,'Тишка','cat','Беспородный',0,'male','open'),(17,'Персик','cat','Беспородный',0,'male','strict'),(22,'Финик','dog','Метис',3,'male','open'),(25,'Плюша','cat','Беспородная',0,'female','strict')]]
accounts={1:dict(id=1,display_name='Анна',role='user',email='user@petmatch.demo',location='Москва',bio='Хочу найти друга'),2:dict(id=2,display_name='Приют «Добрые лапы»',role='shelter',email='shelter@petmatch.demo',location='Москва',bio='Помогаем хвостикам')}
requests=[]; details={1:{},2:{}}; msgs={}; swipes={}
errors=[]; events=[]; saved=set(); reasons={}; dialogues={}
def match_list(uid):
    return [dict(id=r['match_id'],pet=dict(id=r['pet_id'],name=r['pet_name'],photo=r['photo']),partner=accounts[2 if uid==1 else 1],last_message=None) for r in requests if r['match_id']]
def route(r):
    req=r.request;parsed=urlsplit(req.url);path=parsed.path.split('/api',1)[1];query=parse_qs(parsed.query);method=req.method;uid=2 if req.headers.get('authorization')=='Bearer shelter' else 1
    data=req.post_data_json if method in ['POST','PUT'] and 'application/json' in req.headers.get('content-type','') else None; status=200
    if path=='/health':result={'demo':True, 'demo_owners':['Первый приют','Второй приют','Иван']}
    elif path.startswith('/users/') and path.endswith('/photos') and method=='GET':
        result=[{'id':1,'url':'/assets/shelter/demo01.jpg'}] if int(path.split('/')[2])==2 else []
    elif path.startswith('/users/') and path.endswith('/pets') and method=='GET':
        result=[p for p in pets if p['owner_id']==int(path.split('/')[2])]
    elif path.startswith('/users/') and method=='GET':
        target=int(path.split('/')[2]);result=accounts[target].copy();result.pop('email',None)
        d=details[target];result['details']={k:v for k,v in d.items() if k in ['occupation','interests','organization_type'] or (d.get('share_lifestyle')=='yes' and k in ['housing','other_pets','preferred_type'])}
    elif path=='/me':
        if method=='PUT':accounts[uid].update(data)
        result=accounts[uid]
    elif path=='/me/details':
        if method=='PUT':details[uid].update(data)
        result=details[uid]
    elif path=='/my-pets':result=pets if uid==2 else []
    elif path=='/favorites':
        result=[dict(p,request_status=next((x['status'] for x in requests if x['pet_id']==p['id'] and x['user_id']==uid),'')) for p in pets if (uid,p['id']) in saved]
    elif path.startswith('/favorites/'):
        key=(uid,int(path.split('/')[2]))
        if method=='PUT':saved.add(key)
        else:saved.discard(key)
        result={}
    elif path=='/recommendations/event':
        events.append(data);result={}
        kind=data['kind'];key=(uid,data.get('pet_id'))
        if kind=='reason':reasons[key]=data['reason']
        if kind=='undo':
            swipes.pop(key);reasons.pop(key,None)
            result=next(p for p in pets if p['id']==key[1])
        if kind=='reset':
            swipes.clear();reasons.clear()
    elif path=='/recommendations/next':
        rows=[p for p in pets if p['owner_id']!=uid and (uid,p['id']) not in swipes and (uid,p['id']) not in saved and not any(x['pet_id']==p['id'] and x['user_id']==uid for x in requests)]
        facets={'cities':sorted(set(p['details'].get('location','') for p in rows if p['details'].get('location'))),'breeds':sorted(set(p.get('breed','') for p in rows))}
        for key in ['city','type','breed','sex','activity','size']:
            if key in query:rows=[p for p in rows if p.get(key,p['details'].get('location' if key=='city' else key))==query[key][0]]
        if 'restore' in query:rows.sort(key=lambda p:p['id']!=int(query['restore'][0]))
        own=[v for (u,p),v in swipes.items() if u==uid]
        last=next((pid for (u,pid),v in reversed(swipes.items()) if u==uid and not v),None)
        skipped=next((dict(p,reason=reasons.get((uid,last))) for p in pets if p['id']==last),None)
        count=sum(1 for u,p in saved if u==uid)
        compat={'score':70,'coverage':82,'factors':[{'label':'Условия','reason':'Жильё подходит','status':'match'}]}
        explain={'rank_score':65,'components':{'profile':75,'recent':65},'compatibility':compat,'reasons':['Совпадает с вашими пожеланиями','Учитываем условия вашего дома'],'warnings':['Допустимое время в одиночестве уточните у владельца']}
        result={'items':[dict(p,recommendation=explain) for p in rows[:1]], 'total':len(rows),'facets':facets,'favorites_count':count,'last_skip':skipped,'method':'adaptive-hybrid-v2',
                'summary':{'mode':'personalized' if own else 'discovery','likes':own.count(True),'skips':own.count(False),'profile_signals':0,'favorites':count,'interests':[{'label':'Собаки','percent':67,'likes':1,'skips':0}] if own else []}}
    elif path=='/matches':result=match_list(uid)
    elif path.startswith('/matches/') and path.endswith('/messages'):result=msgs.get(int(path.split('/')[2]),[])
    elif path=='/messages':
        result=dict(id=1,text=data['text'],sender_id=uid,created_at='2026-12-24T10:00:00Z')
        msgs.setdefault(data['match_id'],[]).append(result)
    elif path in ['/ai/session','/ai/chat']:
        session=dialogues.setdefault(uid,dict(revision=0,turns=[]))
        session.update(saved_ids=[pid for u,pid in saved if u==uid],applied_ids=[r['pet_id'] for r in requests if r['user_id']==uid])
        result=session
        if method=='DELETE':
            assert query.get('revision')==[str(session['revision'])]
            session.update(revision=session['revision']+1,turns=[])
        if method=='POST':
            assert data['revision']==session['revision']
            assert len(data['messages'])==1 and data['messages'][0]['role']=='user'
            text=data['messages'][0]['content']
            session['revision']+=1
            constraints={'type':'Кошки'}
            if text!='Убрать условие: city':constraints.update(city='Москва')
            compat=[dict(pet_id=p['id'],score=80,coverage=75,factors=[dict(label='Жильё',reason='Подходит для квартиры',status='match')]) for p in pets[2:4]]
            result=dict(answer='Нашёл двух котят. Можете сравнить их или уточнить пожелания.',provider='catalog',pets=[pets[2],pets[3]],revision=session['revision'],
                       compatibility=compat,tools=[dict(name='search_pets',status='ok',count=2)],constraints=constraints,suggestions=['Сравни первых двух','Покажи ещё'],
                       reasons={16:['Спокойный характер подходит для квартиры.'],17:['Подойдёт для семьи с детьми.']},comparison=text=='Сравни первых двух',
                       saved_ids=session['saved_ids'],applied_ids=session['applied_ids'])
            session['turns'].append(dict(text=text,result=result))
    elif path=='/adoption-requests' and method=='GET':result=requests
    elif path=='/adoption-requests' or path=='/swipes':
        pet=next(p for p in pets if p['id']==data['pet_id'])
        if path=='/swipes':
            swipes[(uid,pet['id'])]=data['is_like']
            if not data['is_like']:
                r.fulfill(status=200,content_type='application/json',body=json.dumps({'match':False}));return
        result=next((x for x in requests if x['pet_id']==pet['id']),None)
        if not result:
            rid=len(requests)+1
            result=dict(id=rid,pet_id=pet['id'],user_id=1,owner_id=2,pet_name=pet['name'],owner_name=pet['owner_name'],user_name='Анна',photo=(pet['photos'] or [''])[0],status='new',created_at='2026-12-24 10:00:00',adoption_mode=pet['adoption_mode'],match_id=rid if pet['adoption_mode']=='open' else 0)
            requests.append(result)
    elif path.startswith('/adoption-requests/') and path.endswith('/chat') and method=='POST':
        rr=next(x for x in requests if x['id']==int(path.split('/')[2]))
        if rr['status']=='declined' or (rr['adoption_mode']=='strict' and rr['status']!='approved'):
            result={'error':'Чат пока недоступен'};status=409
        else:
            rr['match_id']=rr['id'];result=rr
    elif path.startswith('/adoption-requests/') and method=='PUT':
        result=next(x for x in requests if x['id']==int(path.split('/')[2]))
        result['status']=data['status']
        if data['status']=='approved':result['match_id']=result['id']
    elif path.startswith('/pets/') and path.endswith('/mode'):
        result=next(p for p in pets if p['id']==int(path.split('/')[2]));result['adoption_mode']=data['adoption_mode']
    elif path.startswith('/pets/') and method=='GET':
        pid=int(path.split('/')[2])
        result=dict(next(p for p in pets if p['id']==pid),is_favorite=(uid,pid) in saved, skipped=swipes.get((uid,pid),True)==False)
    elif path.startswith('/pets/') and method=='PUT':
        result=next(p for p in pets if p['id']==int(path.split('/')[2]))
        if result['owner_id']!=uid:result={'error':'Не ваша анкета'};status=403
        else:result.update(data)
    elif path=='/pets' and method=='POST':
        result=dict(id=99,owner_id=uid,owner_name=accounts[uid]['display_name'],status='available',photos=[],**data);pets.append(result);status=201
    else:result={'error':'unexpected '+path};status=404
    r.fulfill(status=status,content_type='application/json',body=json.dumps(result,ensure_ascii=False))
def launch(browser,uid,width,height):
    context=browser.new_context(viewport={'width':width,'height':height})
    p=context.new_page()
    p.route('**/api/**',route)
    p.on('pageerror',lambda e:errors.append(str(e)))
    p.add_init_script('localStorage.setItem("petmatch.session",'+json.dumps(json.dumps({'token':'shelter' if uid==2 else 'user','user':accounts[uid]}))+')')
    return context,p
with sync_playwright() as pw:
    browser=pw.chromium.launch(**({'executable_path':os.environ['CHROMIUM_PATH']} if os.environ.get('CHROMIUM_PATH') else {}),args=['--no-sandbox'])
    guest=browser.new_context(viewport={'width':1440,'height':900})
    welcome=guest.new_page();welcome.route('**/api/**',route);welcome.on('pageerror',lambda e:errors.append(str(e)))
    welcome.goto(url+'/#/welcome')
    welcome.locator('.landing-copy h1').wait_for()
    welcome.locator('.landing-visual img').evaluate('(img)=>img.decode()')
    welcome.screenshot(path='/tmp/pm-welcome.png')
    assert welcome.locator('.landing').evaluate('(el)=>el.getBoundingClientRect().height >= innerHeight-2')
    welcome.get_by_role('button',name='Разместить анкету').click();welcome.wait_for_url('**/#/auth/register/shelter')
    assert welcome.get_by_role('radio',name='Я приют или хозяин').get_attribute('aria-checked')=='true'
    welcome.goto(url+'/#/welcome');welcome.get_by_role('button',name='Войти',exact=True).click();welcome.wait_for_url('**/#/auth/login')
    welcome.locator('.demo-owners summary').click()
    welcome.locator('select[name=demo_owner]').select_option('2')
    assert welcome.locator('select[name=demo_owner]').input_value()=='2'
    welcome.set_viewport_size({'width':390,'height':844});welcome.goto(url+'/#/welcome')
    assert welcome.locator('#view').evaluate('(el)=>el.scrollWidth <= el.clientWidth + 2')
    welcome.screenshot(path='/tmp/pm-welcome-mobile.png')
    guest.close()
    ctx,p=launch(browser,1,1366,900)
    p.goto(url+'/#/feed');p.locator('.catalog-card').first.wait_for()
    p.locator('.catalog-card img').evaluate('img=>img.decode()')
    p.wait_for_timeout(520)
    assert events==[{'kind':'impression','pet_id':1}],events
    p.screenshot(path='/tmp/pm-feed.png')
    def assert_centered(page,selector):
        result=page.locator(selector).evaluate('(el) => {const r=el.getBoundingClientRect();return {left:r.left,right:innerWidth-r.right,width:r.width};}')
        assert abs(result['left']-result['right'])<=3,result
    assert_centered(p,'.catalog-page')
    assert p.locator('html').get_attribute('data-ui-version')=='5.1'
    assert p.locator('.catalog-card').count()==1
    assert p.get_by_role('button',name='Лента: Для вас',exact=True).count()==0
    assert p.get_by_role('button',name='Лента: Все питомцы',exact=True).count()==0
    assert p.get_by_role('button',name='По одной анкете',exact=True).count()==0
    assert p.locator('button[name=sort]').count()==0
    assert p.locator('.recommendation-insight').count()==1
    assert p.locator('.feed-deck').evaluate('(el)=>{const a=el.getBoundingClientRect(),b=el.querySelector(".catalog-card").getBoundingClientRect();return Math.abs((a.left+a.right)/2-(b.left+b.right)/2)<3;}')
    p.locator('.recommendation-more').first.click()
    assert p.locator('.recommendation-details').first.is_visible()
    assert p.locator('.ranking-components').inner_text().find('75 / 100')!=-1
    assert '82%' in p.locator('.compatibility-coverage').inner_text()
    p.screenshot(path='/tmp/pm-explanation.png')
    city=p.locator('button[name=city]')
    city.click();p.get_by_role('option',name='Казань',exact=True).wait_for()
    p.screenshot(path='/tmp/pm-filter-dropdown.png')
    city.press('ArrowDown');city.press('Enter');p.locator('.catalog-card').filter(has_text='Финик').wait_for()
    assert p.locator('.catalog-card').count()==1
    assert city.get_attribute('aria-expanded')=='false'
    p.get_by_role('button',name='Сбросить',exact=True).click();p.locator('.catalog-card').wait_for()
    p.locator('button[name=type]').click()
    p.get_by_role('option',name='Собаки',exact=True).click();p.locator('.catalog-card').wait_for()
    assert p.locator('.catalog-card').count()==1
    assert p.locator('.catalog-card').get_by_role('button',name='Рич',exact=True).count()==1
    p.get_by_role('button',name='Сбросить',exact=True).click();p.locator('.catalog-card').wait_for()
    assert p.locator('.catalog-card').count()==1
    p.locator('.catalog-card').filter(has_text='Рич').get_by_role('button',name='Рич',exact=True).click()
    p.wait_for_url('**/#/pet/1')
    p.locator('.detail-summary').wait_for()
    p.wait_for_timeout(520)
    assert {'kind':'view','pet_id':1} in events
    p.get_by_role('button',name='В избранное',exact=True).click()
    p.get_by_role('button',name='Убрать из избранного',exact=True).click()
    p.get_by_role('button',name='В избранное',exact=True).wait_for()
    assert not saved and not requests
    p.get_by_role('button',name='Приют «Добрые лапы»',exact=True).click()
    p.wait_for_url('**/#/user/2')
    p.locator('.public-profile-hero').wait_for()
    p.get_by_text('Фотогалерея приюта',exact=True).wait_for()
    p.get_by_role('button',name='Рич',exact=True).click()
    p.wait_for_url('**/#/pet/1')
    p.goto(url+'/#/feed')
    p.locator('.catalog-card .save-pet').click()
    p.locator('.catalog-card').filter(has_text='Пятнашка').wait_for()
    assert saved=={(1,1)} and not requests
    p.locator('.favorites-trigger').click()
    p.locator('.favorite-row').filter(has_text='Рич').wait_for()
    p.screenshot(path='/tmp/pm-favorites.png')
    hidden_count=len(events)
    p.locator('.favorite-remove').click()
    p.locator('.favorites-dialog').get_by_text('Здесь пока пусто').wait_for()
    p.wait_for_timeout(550)
    assert len(events)==hidden_count and not saved
    p.keyboard.press('Escape')
    p.locator('.catalog-card').filter(has_text='Рич').get_by_role('button',name='Хочу познакомиться').click()
    p.get_by_role('dialog').get_by_role('button',name='Перейти в чат').click();p.wait_for_url('**/#/chat/1')
    p.locator('.composer textarea').fill('Здравствуйте!');p.locator('.composer button').click();p.get_by_text('Здравствуйте!',exact=True).wait_for()
    p.goto(url+'/#/feed');p.locator('.catalog-card').filter(has_text='Пятнашка').get_by_role('button',name='Хочу познакомиться').click()
    assert p.get_by_role('dialog').get_by_role('button',name='Перейти в чат').count()==0
    p.get_by_role('dialog').get_by_role('button',name='Мои заявки').click();p.get_by_text('Ожидаем подтверждения владельца.').wait_for()
    p.screenshot(path='/tmp/pm-requests.png')
    p.locator('.request-card').filter(has_text='Рич').get_by_role('button',name='Перейти в чат').click()
    p.wait_for_url('**/#/chat/1/requests')
    p.get_by_role('button',name='К заявкам').click()
    p.wait_for_url('**/#/requests')
    assert_centered(p,'.requests-page')
    c2,s=launch(browser,2,1366,900);s.goto(url+'/#/requests');s.get_by_role('button',name='Подтвердить заявку').click()
    s.locator('.request-card').filter(has_text='Пятнашка').get_by_role('button',name='Перейти в чат').wait_for()
    p.locator('.request-card').filter(has_text='Пятнашка').get_by_role('button',name='Перейти в чат').wait_for(timeout=10000)
    p.goto(url+'/#/assistant');p.locator('.ai-start').wait_for()
    p.locator('.ai-start-art img').evaluate_all('(imgs)=>Promise.all(imgs.map(img=>img.decode()))')
    p.screenshot(path='/tmp/pm50-start.png')
    p.locator('.ai-chat-input').fill('Хочу котёнка');p.get_by_role('button',name='Отправить').click();p.locator('.ai-pet-card').first.wait_for()
    assert p.locator('.ai-pet-card').count()==2
    p.screenshot(path='/tmp/pm-ai.png')
    assert_centered(p,'.ai-chat-panel')
    assert p.locator('.ai-chat-form').is_visible()
    p.locator('.ai-bookmark').first.click()
    p.locator('.ai-bookmark[aria-pressed=true]').wait_for()
    assert (1,16) in saved and len(requests)==2
    p.reload()
    p.locator('.ai-bookmark[aria-pressed=true]').click()
    p.locator('.ai-bookmark').first.wait_for()
    p.wait_for_function('!document.querySelector(".ai-bookmark[aria-pressed=true]")')
    p.get_by_role('button',name='Сравни первых двух').click()
    p.locator('.agent-comparison').wait_for()
    p.get_by_role('button',name='Убрать условие «Москва»').click()
    p.get_by_role('button',name='Убрать условие «Москва»').wait_for(state='detached')
    assert dialogues[1]['turns'][-1]['text']=='Убрать условие: city'
    p.locator('.from-agent').last.locator('.ai-pet-card').first.get_by_role('button',name='Хочу познакомиться').click()
    assert len(requests)==2
    p.get_by_role('dialog').get_by_role('button',name='Подтвердить заявку').click()
    p.get_by_role('dialog').get_by_role('button',name='Перейти в чат').wait_for()
    s.goto(url+'/#/add');s.locator('input[name=name]').fill('Тестовый питомец');s.locator('select[name=type]').select_option('rabbit');s.locator('select[name=sex]').select_option('male');s.locator('input[name=adoption_mode][value=strict]').check()
    s.locator('textarea[name=health]').fill('Нужны осмотры');s.locator('select[name=toilet]').select_option('Приучен к лотку');s.locator('textarea[name=ideal_family]').fill('Спокойная семья');s.screenshot(path='/tmp/pm-add.png')
    s.get_by_role('button',name='Опубликовать анкету').click();s.wait_for_url('**/#/pet/99');s.get_by_text('Тестовый питомец',exact=True).wait_for()
    assert pets[-1]['type']=='rabbit' and pets[-1]['details']['sex']=='male' and pets[-1]['adoption_mode']=='strict' and pets[-1]['details']['health']=='Нужны осмотры'
    assert pets[-1]['details']['toilet']=='Приучен к лотку'
    s.get_by_role('button',name='Редактировать анкету').click();s.wait_for_url('**/#/edit-pet/99')
    assert s.locator('textarea[name=ideal_family]').input_value()=='Спокойная семья'
    s.locator('textarea[name=ideal_family]').fill('Семья с опытом');s.get_by_role('button',name='Сохранить изменения').click();s.wait_for_url('**/#/pet/99');s.get_by_text('Семья с опытом',exact=True).wait_for()
    s.goto(url+'/#/profile');s.get_by_role('button',name='Мои питомцы (7)').click()
    s.locator('select[aria-label="Режим для Тестовый питомец"]').select_option('open')
    s.get_by_text('Режим изменён для новых заявок').wait_for()
    s.screenshot(path='/tmp/pm-profile.png')
    p.goto(url+'/#/profile');p.locator('select[name=housing]').select_option('Квартира');p.locator('input[name=occupation]').fill('Студентка');p.locator('input[name=share_lifestyle]').check();p.locator('select[name=preferred_type]').select_option('Кошка');p.locator('input[name=strict_type]').check();p.get_by_role('button',name='Сохранить профиль').click();p.get_by_text('Профиль сохранён').wait_for()
    assert details[1]['housing']=='Квартира' and details[1]['strict_type']=='yes'
    s.goto(url+'/#/user/1');s.get_by_text('Студентка',exact=True).wait_for();s.get_by_text('Квартира',exact=True).wait_for()
    assert s.get_by_text('user@petmatch.demo',exact=True).count()==0
    p.goto(url+'/#/chats');p.locator('.chat-item').first.wait_for()
    p.locator('.chat-item').first.get_by_role('button',name='Приют «Добрые лапы»',exact=True).click();p.wait_for_url('**/#/user/2')
    # One dislike advances the only card and never creates an adoption request.
    p.goto(url+'/#/feed');p.locator('.catalog-card').wait_for()
    before_name=p.locator('.catalog-card .pet-name').inner_text()
    before_requests=len(requests)
    p.locator('.catalog-card .skip-btn').click()
    p.wait_for_function('(name)=>{const e=document.querySelector(".catalog-card .pet-name");return e&&e.textContent!==name;}',arg=before_name)
    assert p.locator('.catalog-card').count()==1
    assert len(requests)==before_requests
    p.locator('.feed-reason-btn').click()
    p.screenshot(path='/tmp/pm-reason.png')
    p.locator('.skip-reason[data-reason=age]').click()
    p.locator('.feed-reason-btn').filter(has_text='Возраст').wait_for()
    assert reasons and len(requests)==before_requests
    p.locator('.undo-skip').click()
    p.locator('.catalog-card').filter(has_text=before_name).wait_for()
    assert not reasons and len(requests)==before_requests
    p.locator('.catalog-card .save-pet').click()
    p.locator('.favorites-count').filter(has_text='1').wait_for()
    p.goto(url+'/#/profile')
    p.locator('.feed-insights summary').click()
    p.locator('.interest-row').wait_for()
    p.screenshot(path='/tmp/pm-insights.png')
    p.locator('.insights-reset').click()
    p.locator('.insights-confirmation').get_by_text('Отмена',exact=True).click()
    assert not any(e['kind']=='reset' for e in events)
    p.locator('.insights-reset').click()
    p.locator('.insights-confirm').click()
    p.get_by_text('История подбора сброшена',exact=True).wait_for()
    assert events[-1]=={'kind':'reset'} and saved and len(requests)==before_requests
    mobile,mp=launch(browser,1,390,844);mp.goto(url+'/#/feed');mp.locator('.catalog-card').first.wait_for();mp.screenshot(path='/tmp/pm-mobile.png')
    mp.locator('.favorites-trigger').click()
    mp.locator('.favorite-row').wait_for()
    mp.screenshot(path='/tmp/pm-mobile-favorites.png')
    mp.locator('.favorite-apply').click()
    mp.get_by_role('dialog',name='Заявка отправлена').wait_for()
    assert len(requests)==before_requests+1
    mp.get_by_role('button',name='Продолжить просмотр').click()
    mp.locator('.mobile-filters').click()
    mp.locator('button[name=city]').click();mp.get_by_role('option',name='Москва',exact=True).wait_for()
    assert mp.locator('#view').evaluate('(el)=>el.scrollWidth <= el.clientWidth+2')
    mp.get_by_role('option',name='Москва',exact=True).click()
    for hash in ['#/feed','#/profile','#/assistant','#/requests','#/add','#/user/2','#/pet/99']:
        mp.goto(url+'/'+hash);mp.wait_for_timeout(250)
        assert mp.evaluate('document.documentElement.scrollWidth <= innerWidth'),hash
        assert mp.locator('#view').evaluate('(el)=>el.scrollWidth <= el.clientWidth + 2'),hash
    mp.goto(url+'/#/assistant');mp.locator('.ai-pet-card').first.wait_for()
    mp.screenshot(path='/tmp/pm50-agent-mobile.png')
    assert mp.locator('.ai-chat-feed').evaluate('(el)=>el.scrollWidth <= el.clientWidth + 2')
    mp.get_by_role('button',name='Новый диалог').click()
    mp.get_by_role('dialog').get_by_role('button',name='Начать заново').click()
    mp.locator('.ai-start').wait_for()
    assert dialogues[1]['turns']==[]
    mp.screenshot(path='/tmp/pm50-start-mobile.png')
    assert not errors,errors
    browser.close()
server.shutdown()
print('PASS: mocked browser flows (single-card ranking, filters, visible impressions and views, skip reason, undo, bookmarks, reset, open/strict, two roles, chat, AI cards, pet form, profile, mobile)')
