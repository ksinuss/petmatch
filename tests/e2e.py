"""Fresh isolated demo only. Writes a request, chat, user preferences and a history reset."""
import os
from playwright.sync_api import sync_playwright

base = os.environ.get("PM_WEB", "http://localhost:3000")
api = os.environ.get("PM_DIRECT_API")
errors = []
with sync_playwright() as pw:
    browser = pw.chromium.launch(executable_path=os.environ.get("CHROMIUM_PATH"))
    def login(role, destination):
        p = browser.new_page()
        p.set_default_timeout(10000)
        if api:
            # Local development without nginx. Forward real HTTP, preserving auth headers.
            def forward(route):
                endpoint = api + route.request.url.split("/api/", 1)[1]
                route.fulfill(response=route.fetch(url=endpoint))
            p.route("**/api/**", forward)
        p.on("pageerror", lambda e: errors.append(str(e)))
        p.goto(base + "/#/auth/login")
        p.get_by_role("button", name="Войти как " + role, exact=True).click()
        p.wait_for_url("**/#/" + destination)
        return p

    user = login("пользователь", "feed")
    shelter = login("приют", "profile")
    user.locator(".catalog-card").wait_for()
    assert user.locator(".catalog-card").count() == 1
    user.locator(".save-pet").click()
    user.locator(".favorites-count").filter(has_text="1").wait_for()
    user.locator(".favorites-trigger").click()
    user.locator(".favorite-remove").click()
    user.locator(".favorites-dialog").get_by_text("Здесь пока пусто").wait_for()
    user.keyboard.press("Escape")
    user.locator(".skip-btn").click()
    user.locator(".feed-reason-btn").click()
    user.locator(".skip-reason[data-reason=age]").click()
    user.locator(".feed-reason-btn").filter(has_text="Возраст").wait_for()
    name = user.locator(".last-skip strong").inner_text()
    user.locator(".undo-skip").click()
    user.locator(".catalog-title .pet-name").filter(has_text=name).wait_for()
    user.get_by_role("button", name="Ещё фильтры").click()
    user.locator("button[name=mode]").click()
    user.get_by_role("option", name="С подтверждением", exact=True).click()
    user.locator(".catalog-card").get_by_text("С подтверждением",exact=True).wait_for()
    user.locator("input[name=query]").fill("Пятнашка")
    user.locator(".catalog-title .pet-name").filter(has_text="Пятнашка").wait_for()
    name = user.locator(".catalog-title .pet-name").inner_text()
    user.locator(".like-btn").click()
    dialog = user.get_by_role("dialog")
    dialog.wait_for()
    assert not dialog.get_by_text("Перейти в чат").count()
    dialog.get_by_text("Мои заявки").click()
    user.locator(".request-card").wait_for()
    shelter.goto(base + "/#/requests")
    card = shelter.locator(".request-card").filter(has_text=name)
    card.get_by_text("Подтвердить заявку").click()
    card.get_by_text("Перейти в чат").click()
    user.locator(".request-card").filter(has_text=name).get_by_text("Перейти в чат").click(timeout=15000)
    user.locator(".composer textarea").fill("Тест знакомства")
    user.locator(".composer button").click()
    shelter.get_by_text("Тест знакомства", exact=True).wait_for()
    user.goto(base + "/#/profile")
    user.locator("select[name=preferred_type]").select_option("Кошка")
    user.locator("input[name=strict_type]").check()
    user.get_by_role("button", name="Сохранить профиль").click()
    user.get_by_text("Профиль сохранён").wait_for()
    user.goto(base + "/#/assistant")
    user.get_by_role("button", name="Подбери по моему профилю", exact=True).click()
    with user.expect_response("**/api/ai/chat", timeout=45000) as message:
        user.get_by_role("button", name="Отправить", exact=True).click()
    result = message.value.json()
    user.locator(".ai-pet-card").first.wait_for()
    assert result["pets"] and all(p["type"]=="cat" and p["name"]!=name for p in result["pets"])
    # Session zero is a valid precondition. A second page load must recover the
    # displayed cards and their exact order for ordinal references to work.
    assert message.value.request.post_data_json["revision"] == 0
    assert result["revision"] == 1
    selected_ids = [pet["id"] for pet in result["pets"]]
    assert len(selected_ids) >= 3, selected_ids
    with user.expect_response("**/api/ai/session") as session:
        user.reload()
    user.locator(".ai-pet-card").first.wait_for()
    saved = session.value.json()
    assert saved["revision"] == 1 and len(saved["turns"]) == 1
    assert [int(card.get_attribute("data-pet")) for card in user.locator(".ai-pet-card").all()] == selected_ids

    def ask(text, revision):
        user.locator(".ai-chat-input").fill(text)
        with user.expect_response("**/api/ai/chat", timeout=45000) as response:
            user.get_by_role("button", name="Отправить", exact=True).click()
        assert response.value.ok
        sent = response.value.request.post_data_json
        assert sent["revision"] == revision and sent["messages"] == [{"role":"user", "content":text}]
        answer = response.value.json()
        assert answer["revision"] == revision + 1
        user.locator(".from-agent").nth(revision).wait_for()
        return answer

    compared = ask("Сравни первую и третью", 1)
    assert compared["comparison"] and {p["id"] for p in compared["pets"]} == {selected_ids[0], selected_ids[2]}
    user.locator(".agent-comparison").wait_for()
    assert user.locator(".agent-comparison thead button").count() == 2

    guide = ask("Как подготовить дом к появлению кошки?", 2)
    assert guide["intent"] == "care_advice" and guide["sources"]
    assert user.locator(".ai-sources a").first.get_attribute("href") == guide["sources"][0]["url"]
    explained = ask("Почему первый?", 3)
    chosen = compared["pets"][0]["id"]
    assert explained["pets"][0]["id"] == chosen and explained["reasons"][str(chosen)]
    current_card = user.locator(".from-agent").last.locator(".ai-pet-card").first
    current_card.get_by_role("button", name="Хочу познакомиться").click()
    user.get_by_role("dialog").get_by_role("button", name="Отмена").click()
    # Cancelling must leave the pet available. Preparing via chat also requires
    # an explicit action and must not silently submit the application.
    ready = ask("Подготовь заявку на первого", 4)
    assert ready["confirmation_pet_id"] == chosen and chosen not in ready.get("applied_ids", [])
    user.locator(".from-agent").last.get_by_role("button", name="Подтвердить заявку").wait_for()
    user.get_by_role("button", name="Новый диалог").click()
    with user.expect_response("**/api/ai/session?revision=5") as reset:
        user.get_by_role("dialog").get_by_role("button", name="Начать заново").click()
    assert reset.value.request.method == "DELETE" and reset.value.json()["revision"] == 6
    user.reload()
    user.locator(".ai-start").wait_for()
    assert user.locator(".ai-pet-card").count() == 0

    user.goto(base + "/#/profile")
    user.locator(".feed-insights summary").click()
    user.locator(".insights-reset").click()
    user.locator(".insights-confirm").click()
    user.get_by_text("История подбора сброшена", exact=False).wait_for()
    user.goto(base + "/#/requests")
    user.locator(".request-card").filter(has_text=name).get_by_text("Перейти в чат").click()
    user.get_by_text("Тест знакомства", exact=True).wait_for()
    assert not errors, errors
    browser.close()
    print("PASS: real API, single card, favorites, reason, undo, filters, two roles, strict approval, message delivery, strict profile, AI session/reload, ordinal comparison, care sources, explanations, confirmation and reset retains chat")
