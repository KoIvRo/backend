const element = (id) => document.getElementById(id);

let token = sessionStorage.getItem('fitness_token');
let currentUser = null;
let selectedClass = null;

const errorMessages = {
  400: 'Проверьте заполнение полей.',
  401: 'Неверный логин или пароль. Войдите снова.',
  403: 'Нет прав для этого действия.',
  404: 'Запись не найдена или уже удалена.',
  409: 'Действие невозможно: запись уже существует или мест нет.',
  429: 'Слишком много попыток. Попробуйте позже.',
};

function showMessage(value) {
  element('message').textContent = value || '';
}

// Все вызовы API проходят здесь: добавляем JWT и превращаем HTTP-ошибки в текст.
async function apiRequest(path, options = {}) {
  const headers = {
    'Content-Type': 'application/json',
    ...(token ? { Authorization: `Bearer ${token}` } : {}),
    ...options.headers,
  };

  let response;
  try {
    response = await fetch(path, { ...options, headers });
  } catch {
    throw new Error('Нет соединения с сервером.');
  }

  let data = null;
  if (response.status !== 204) {
    try {
      data = await response.json();
    } catch {
      // Ответ без JSON всё равно обрабатываем по HTTP-статусу.
    }
  }

  if (!response.ok) {
    const explanation = errorMessages[response.status] || 'Ошибка сервера.';
    throw new Error(data?.error ? `${explanation} (${data.error})` : explanation);
  }

  return data;
}

function classFromForm(form) {
  const fields = Object.fromEntries(new FormData(form));
  return {
    name: fields.name.trim(),
    trainer: fields.trainer.trim(),
    starts_at: new Date(fields.starts_at).toISOString(),
    capacity: Number(fields.capacity),
  };
}

function localDateTime(value) {
  const date = new Date(value);
  const local = new Date(date.getTime() - date.getTimezoneOffset() * 60000);
  return local.toISOString().slice(0, 16);
}

// Авторизация влияет только на видимость кнопок; права всегда проверяет сервер.
function showAuthState() {
  element('identity').textContent = currentUser
    ? `Вы вошли: ${currentUser.username}`
    : 'Гость';
  element('login-form').hidden = Boolean(currentUser);
  element('logout').hidden = !currentUser;
  element('create-panel').hidden = !currentUser;
  element('signup-panel').hidden = !currentUser;

  const canEdit = currentUser && selectedClass && (
    currentUser.role === 'admin' || selectedClass.owner_id === currentUser.id
  );
  element('edit-panel').hidden = !canEdit;
}

async function loadCurrentUser() {
  if (token) {
    try {
      currentUser = await apiRequest('/auth/me');
    } catch {
      token = null;
      currentUser = null;
      sessionStorage.removeItem('fitness_token');
    }
  }
  showAuthState();
}

// Создаём DOM-узлы. Текст из БД никогда не передаётся в innerHTML.
function classCard(item) {
  const card = document.createElement('article');
  card.className = 'card';

  const title = document.createElement('h3');
  title.textContent = item.name;

  const info = document.createElement('p');
  info.textContent = `${item.trainer} · ${new Date(item.starts_at).toLocaleString('ru-RU')} · мест: ${item.capacity}`;

  const button = document.createElement('button');
  button.textContent = 'Подробнее';
  button.addEventListener('click', () => openClass(item.id));

  card.append(title, info, button);
  return card;
}

async function loadClasses() {
  try {
    const classes = await apiRequest('/api/classes');
    const list = element('classes');
    list.replaceChildren();

    for (const item of classes) {
      list.append(classCard(item));
    }
    if (classes.length === 0) {
      list.textContent = 'Занятий пока нет.';
    }
  } catch (error) {
    showMessage(error.message);
  }
}

async function openClass(id) {
  try {
    const item = await apiRequest(`/api/classes/${id}`);
    const signups = await apiRequest(`/api/classes/${id}/signups`);
    selectedClass = item;

    element('list-view').hidden = true;
    element('detail-view').hidden = false;
    element('detail-title').textContent = item.name;
    element('detail-info').textContent = `Тренер: ${item.trainer} · ${new Date(item.starts_at).toLocaleString('ru-RU')} · мест: ${item.capacity}`;

    const signupList = element('signups');
    signupList.replaceChildren();
    for (const signup of signups) {
      const line = document.createElement('p');
      line.textContent = `${signup.client} · ${signup.phone}`;
      signupList.append(line);
    }
    if (signups.length === 0) {
      signupList.textContent = 'Пока никто не записан.';
    }

    const form = element('edit-form');
    for (const field of ['name', 'trainer', 'capacity']) {
      form.elements[field].value = item[field];
    }
    form.elements.starts_at.value = localDateTime(item.starts_at);

    showAuthState();
    showMessage('');
  } catch (error) {
    showMessage(error.message);
  }
}

function backToList() {
  selectedClass = null;
  element('detail-view').hidden = true;
  element('list-view').hidden = false;
  loadClasses();
}

// Формы входа и изменений.
element('login-form').addEventListener('submit', async (event) => {
  event.preventDefault();
  try {
    const credentials = Object.fromEntries(new FormData(event.target));
    const result = await apiRequest('/auth/login', {
      method: 'POST',
      body: JSON.stringify(credentials),
    });
    token = result.access_token;
    sessionStorage.setItem('fitness_token', token);
    await loadCurrentUser();
    showMessage('Вход выполнен.');
  } catch (error) {
    showMessage(error.message);
  }
});

element('logout').addEventListener('click', () => {
  token = null;
  currentUser = null;
  sessionStorage.removeItem('fitness_token');
  showAuthState();
  showMessage('Вы вышли.');
});

element('create-form').addEventListener('submit', async (event) => {
  event.preventDefault();
  try {
    await apiRequest('/api/classes', {
      method: 'POST',
      body: JSON.stringify(classFromForm(event.target)),
    });
    event.target.reset();
    await loadClasses();
    showMessage('Занятие создано.');
  } catch (error) {
    showMessage(error.message);
  }
});

element('edit-form').addEventListener('submit', async (event) => {
  event.preventDefault();
  try {
    await apiRequest(`/api/classes/${selectedClass.id}`, {
      method: 'PUT',
      body: JSON.stringify(classFromForm(event.target)),
    });
    await openClass(selectedClass.id);
    showMessage('Изменения сохранены.');
  } catch (error) {
    showMessage(error.message);
  }
});

element('delete').addEventListener('click', async () => {
  if (!confirm('Удалить занятие?')) return;
  try {
    await apiRequest(`/api/classes/${selectedClass.id}`, { method: 'DELETE' });
    backToList();
    showMessage('Занятие удалено.');
  } catch (error) {
    showMessage(error.message);
  }
});

element('signup-form').addEventListener('submit', async (event) => {
  event.preventDefault();
  try {
    await apiRequest(`/api/classes/${selectedClass.id}/signups`, {
      method: 'POST',
      body: JSON.stringify(Object.fromEntries(new FormData(event.target))),
    });
    event.target.reset();
    await openClass(selectedClass.id);
    showMessage('Клиент записан.');
  } catch (error) {
    showMessage(error.message);
  }
});

element('refresh').addEventListener('click', loadClasses);
element('back').addEventListener('click', backToList);

// Второе окно получает событие и перечитывает данные без F5.
const events = new EventSource('/api/events');
for (const type of ['class_created', 'class_updated', 'class_deleted', 'signup_created']) {
  events.addEventListener(type, () => {
    loadClasses();
    if (selectedClass) openClass(selectedClass.id);
  });
}

loadCurrentUser();
loadClasses();
