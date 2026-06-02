# Схема данных и API спецификация REChain IDE

## Обзор

Этот документ определяет полную схему данных и API спецификацию для REChain Quantum-CrossAI IDE Engine. Все API используют JSON формат и следуют RESTful принципам.

## Версионирование API

Все API endpoints включают версию в пути:
- `v1` - Текущая стабильная версия
- `v2` - Следующая версия (в разработке)

Пример: `/api/v1/tasks`

## Аутентификация и авторизация

### Токены доступа
```
Authorization: Bearer <jwt_token>
```

### API Keys (для внешних интеграций)
```
X-API-Key: <api_key>
```

## Основные сущности данных

### 1. Пользователь (User)
```json
{
  "id": "usr_abc123def456",
  "email": "user@example.com",
  "username": "johndoe",
  "name": "John Doe",
  "avatar_url": "https://example.com/avatar.jpg",
  "created_at": "2024-01-15T10:30:00Z",
  "updated_at": "2024-01-15T10:30:00Z",
  "preferences": {
    "theme": "dark",
    "language": "en",
    "default_model": "gpt-4"
  },
  "limits": {
    "max_concurrent_tasks": 10,
    "daily_task_limit": 100,
    "monthly_cost_limit": 100.0
  },
  "stats": {
    "total_tasks": 150,
    "success_rate": 0.95,
    "avg_response_time": 2.5
  }
}
```

### 2. Проект (Project)
```json
{
  "id": "proj_xyz789uvw012",
  "name": "My Awesome Project",
  "description": "A quantum computing application",
  "owner_id": "usr_abc123def456",
  "repository_url": "https://github.com/user/repo",
  "default_branch": "main",
  "created_at": "2024-01-15T10:30:00Z",
  "updated_at": "2024-01-15T10:30:00Z",
  "settings": {
    "auto_sync": true,
    "code_style": "standard",
    "test_framework": "jest"
  },
  "metadata": {
    "language": "typescript",
    "framework": "react",
    "lines_of_code": 15000,
    "file_count": 250
  }
}
```

### 3. Задача (Task)
```json
{
  "id": "task_1234567890abcdef",
  "schema_version": "1.0.0",
  "type": "code_generation",
  "status": "completed",
  "input": "Create a React component for user profile",
  "context": [
    {
      "type": "file",
      "path": "src/components/UserCard.tsx",
      "rev": "a1b2c3d4"
    }
  ],
  "constraints": [
    {
      "key": "max_cost_usd",
      "value": 0.10
    },
    {
      "key": "max_latency_ms", 
      "value": 5000
    },
    {
      "key": "min_quality_score",
      "value": 0.8
    }
  ],
  "metadata": {
    "project_id": "proj_xyz789uvw012",
    "user_id": "usr_abc123def456",
    "priority": "normal",
    "source": "vscode_extension"
  },
  "results": {
    "selected_models": ["gpt-4", "claude-3"],
    "final_diff": "diff --git a/src/components/Profile.tsx b/src/components/Profile.tsx\n+// New component",
    "confidence": 0.92,
    "quality_score": 0.88,
    "total_cost_usd": 0.05,
    "total_latency_ms": 1200
  },
  "timestamps": {
    "created_at": "2024-01-15T10:30:00Z",
    "started_at": "2024-01-15T10:30:01Z",
    "completed_at": "2024-01-15T10:30:02Z",
    "updated_at": "2024-01-15T10:30:02Z"
  }
}
```

### 4. Модель AI (AIModel)
```json
{
  "id": "model_gpt4_0125",
  "name": "GPT-4 Turbo",
  "provider": "openai",
  "version": "0125-preview",
  "capabilities": ["code_generation", "refactoring", "debugging"],
  "cost_per_1k_tokens": {
    "input": 0.01,
    "output": 0.03
  },
  "limits": {
    "max_tokens": 128000,
    "max_requests_per_minute": 10000
  },
  "performance": {
    "avg_latency_ms": 1200,
    "success_rate": 0.99,
    "quality_score": 0.92
  },
  "status": "available",
  "last_updated": "2024-01-15T10:30:00Z"
}
```

### 5. Артефакт (Artifact)
```json
{
  "id": "art_abcdef123456",
  "task_id": "task_1234567890abcdef",
  "type": "code_diff",
  "content": "diff --git a/file.txt b/file.txt\n+new line",
  "format": "git_diff",
  "size_bytes": 1024,
  "sha256": "a1b2c3d4e5f6...",
  "storage_url": "https://storage.example.com/artifacts/abc",
  "created_at": "2024-01-15T10:30:00Z"
}
```

## API Endpoints

### Аутентификация

#### POST /api/v1/auth/login
Аутентификация пользователя
```json
{
  "email": "user@example.com",
  "password": "secure_password"
}
```

Response:
```json
{
  "access_token": "eyJhbGciOiJIUzI1NiIs...",
  "refresh_token": "eyJhbGciOiJIUzI1NiIs...",
  "expires_in": 3600,
  "user": { /* User object */ }
}
```

#### POST /api/v1/auth/refresh
Обновление access token
```json
{
  "refresh_token": "eyJhbGciOiJIUzI1NiIs..."
}
```

### Пользователи

#### GET /api/v1/users/me
Получение информации о текущем пользователе

#### PUT /api/v1/users/me
Обновление профиля пользователя

#### GET /api/v1/users/{user_id}/projects
Получение проектов пользователя

### Проекты

#### GET /api/v1/projects
Получение списка проектов (с пагинацией)

#### POST /api/v1/projects
Создание нового проекта
```json
{
  "name": "New Project",
  "description": "Project description",
  "repository_url": "https://github.com/user/repo"
}
```

#### GET /api/v1/projects/{project_id}
Получение информации о проекте

#### PUT /api/v1/projects/{project_id}
Обновление проекта

#### DELETE /api/v1/projects/{project_id}
Удаление проекта

#### POST /api/v1/projects/{project_id}/sync
Синхронизация с репозиторием

### Задачи

#### GET /api/v1/tasks
Получение списка задач (с фильтрацией и пагинацией)
Query parameters:
- `project_id`: Фильтр по проекту
- `status`: Фильтр по статусу (pending, running, completed, failed)
- `type`: Фильтр по типу задачи
- `limit`: Количество результатов (default: 50)
- `offset`: Смещение для пагинации

#### POST /api/v1/tasks
Создание новой задачи
```json
{
  "type": "code_generation",
  "input": "Create a function to calculate factorial",
  "context": [
    {
      "type": "file",
      "path": "src/math/utils.ts"
    }
  ],
  "constraints": [
    {
      "key": "max_cost_usd",
      "value": 0.05
    }
  ],
  "metadata": {
    "project_id": "proj_xyz789uvw012",
    "priority": "normal"
  }
}
```

Response:
```json
{
  "task_id": "task_1234567890abcdef",
  "status": "pending",
  "estimated_wait_time": 5,
  "webhook_url": "https://api.rechain.ai/webhooks/tasks/task_1234567890abcdef"
}
```

#### GET /api/v1/tasks/{task_id}
Получение информации о задаче

#### GET /api/v1/tasks/{task_id}/status
Получение статуса задачи (легковесный endpoint)

#### GET /api/v1/tasks/{task_id}/artifacts
Получение артефактов задачи

#### POST /api/v1/tasks/{task_id}/cancel
Отмена выполнения задачи

#### POST /api/v1/tasks/{task_id}/feedback
Отправка feedback по результату задачи
```json
{
  "rating": 5,
  "comment": "Great code generation!",
  "improvements": "Could be more efficient"
}
```

### Модели AI

#### GET /api/v1/models
Получение списка доступных моделей

#### GET /api/v1/models/{model_id}
Получение информации о модели

#### GET /api/v1/models/{model_id}/health
Проверка здоровья модели

#### GET /api/v1/models/{model_id}/metrics
Получение метрик производительности модели

### Мониторинг

#### GET /api/v1/metrics
Получение системных метрик

#### GET /api/v1/health
Проверка здоровья системы

#### GET /api/v1/health/detailed
Детальная проверка здоровья всех компонентов

#### GET /api/v1/stats
Статистика использования системы

### Webhooks

#### POST /api/v1/webhooks
Регистрация webhook
```json
{
  "url": "https://example.com/webhook",
  "events": ["task.completed", "task.failed"],
  "secret": "webhook_secret"
}
```

## WebSocket API

### Подключение
```
wss://api.rechain.ai/ws/v1?token=<access_token>
```

### События

#### task.update
Обновление статуса задачи
```json
{
  "event": "task.update",
  "data": {
    "task_id": "task_1234567890abcdef",
    "status": "running",
    "progress": 0.5,
    "estimated_completion": "2024-01-15T10:30:30Z"
  }
}
```

#### task.completed
Задача завершена
```json
{
  "event": "task.completed",
  "data": {
    "task_id": "task_1234567890abcdef",
    "results": { /* Task results */ }
  }
}
```

#### system.alert
Системное оповещение
```json
{
  "event": "system.alert",
  "data": {
    "level": "warning",
    "message": "High latency detected",
    "component": "orchestrator"
  }
}
```

## Пагинация

Все списковые endpoints поддерживают пагинацию:

### Request
```
GET /api/v1/tasks?limit=20&offset=40
```

### Response
```json
{
  "items": [ /* array of items */ ],
  "pagination": {
    "total": 150,
    "limit": 20,
    "offset": 40,
    "has_more": true,
    "next_url": "/api/v1/tasks?limit=20&offset=60"
  }
}
```

## Фильтрация

Поддерживается фильтрация по полям:

```
GET /api/v1/tasks?status=completed&type=code_generation&project_id=proj_xyz
```

## Сортировка

```
GET /api/v1/tasks?sort=-created_at  # По убыванию даты создания
GET /api/v1/tasks?sort=status       # По возрастанию статуса
```

## Ошибки

### Формат ошибки
```json
{
  "error": {
    "code": "invalid_input",
    "message": "Invalid input parameters",
    "details": {
      "field": "email",
      "reason": "must be a valid email address"
    },
    "request_id": "req_1234567890abcdef",
    "timestamp": "2024-01-15T10:30:00Z"
  }
}
```

### Коды ошибок
- `authentication_required`: Требуется аутентификация
- `invalid_token`: Невалидный токен
- `insufficient_permissions`: Недостаточно прав
- `resource_not_found`: Ресурс не найден
- `invalid_input`: Невалидные входные данные
- `rate_limit_exceeded`: Превышен лимит запросов
- `service_unavailable`: Сервис временно недоступен
- `internal_error`: Внутренняя ошибка сервера

## Rate Limiting

- **Аутентифицированные пользователи**: 1000 запросов в час
- **API Keys**: 10000 запросов в час
- **WebSocket соединения**: 10 одновременных соединений на пользователя

Headers:
```
X-RateLimit-Limit: 1000
X-RateLimit-Remaining: 950
X-RateLimit-Reset: 1642252800
```

## Webhooks

### Подписка на события
1. `task.created`: Создана новая задача
2. `task.updated`: Обновлена задача
3. `task.completed`: Задача завершена
4. `task.failed`: Задача завершилась с ошибкой
5. `model.updated`: Обновлена информация о модели

### Подпись webhook
Все webhook запросы подписываются заголовком:
```
X-Webhook-Signature: sha256=<signature>
```

## База данных схема

### Таблицы

#### users
```sql
CREATE TABLE users (
    id VARCHAR(64) PRIMARY KEY,
    email VARCHAR(255) UNIQUE NOT NULL,
    username VARCHAR(100) UNIQUE NOT NULL,
    name VARCHAR(255),
    avatar_url TEXT,
    password_hash VARCHAR(255),
    preferences JSONB,
    limits JSONB,
    stats JSONB,
    created_at TIMESTAMP WITH TIME ZONE DEFAULT NOW(),
    updated_at TIMESTAMP WITH TIME ZONE DEFAULT NOW()
);
```

#### projects
```sql
CREATE TABLE projects (
    id VARCHAR(64) PRIMARY KEY,
    name VARCHAR(255) NOT NULL,
    description TEXT,
    owner_id VARCHAR(64) REFERENCES users(id),
    repository_url TEXT,
    default_branch VARCHAR(100),
    settings JSONB,
    metadata JSONB,
    created_at TIMESTAMP WITH TIME ZONE DEFAULT NOW(),
    updated_at TIMESTAMP WITH TIME ZONE DEFAULT NOW()
);
```

#### tasks
```sql
CREATE TABLE tasks (
    id VARCHAR(64) PRIMARY KEY,
    schema_version VARCHAR(20) NOT NULL,
    type VARCHAR(50) NOT NULL,
    status VARCHAR(20) NOT NULL,
    input TEXT NOT NULL,
    context JSONB,
    constraints JSONB,
    metadata JSONB,
    results JSONB,
    timestamps JSONB,
    created_at TIMESTAMP WITH TIME ZONE DEFAULT NOW(),
    updated_at TIMESTAMP WITH TIME ZONE DEFAULT NOW(),
    INDEX idx_tasks_user (metadata->>'user_id'),
    INDEX idx_tasks_project (metadata->>'project_id'),
    INDEX idx_tasks_status (status),
    INDEX idx_tasks_created (created_at)
);
```

#### ai_models
```sql
CREATE TABLE ai_models (
    id VARCHAR(64) PRIMARY KEY,
    name VARCHAR(255) NOT NULL,
    provider VARCHAR(100) NOT NULL,
    version VARCHAR(50),
    capabilities JSONB,
    cost_per_1k_tokens JSONB,
    limits JSONB,
    performance JSONB,
    status VARCHAR(20) NOT NULL,
    last_updated TIMESTAMP WITH TIME ZONE DEFAULT NOW(),
    INDEX idx_models_status (status),
    INDEX idx_models_provider (provider)
);
```

#### artifacts
```sql
CREATE TABLE artifacts (
    id VARCHAR(64) PRIMARY KEY,
    task_id VARCHAR(64) REFERENCES tasks(id),
    type VARCHAR(50) NOT NULL,
    content TEXT,
    format VARCHAR(50),
    size_bytes INTEGER,
    sha256 VARCHAR(64),
    storage_url TEXT,
    created_at TIMESTAMP WITH TIME ZONE DEFAULT NOW(),
    INDEX idx_artifacts_task (task_id),
    INDEX idx_artifacts_type (type)
);
```

#### webhooks
```sql
CREATE TABLE webhooks (
    id VARCHAR(64) PRIMARY KEY,
    user_id VARCHAR(64) REFERENCES users(id),
    url TEXT NOT NULL,
    events JSONB NOT NULL,
    secret VARCHAR(255) NOT NULL,
    is_active BOOLEAN DEFAULT TRUE,
    last_delivery_at TIMESTAMP WITH TIME ZONE,
    created_at TIMESTAMP WITH TIME ZONE DEFAULT NOW(),
    updated_at TIMESTAMP WITH TIME ZONE DEFAULT NOW()
);
```

## Миграции базы данных

Используется система миграций с нумерацией:
```
001_initial_schema.sql
002_add_user_preferences.sql
003_add_task_metrics.sql
```

## Интеграция с внешними системами

### Git Providers
- GitHub API v4 (GraphQL)
- GitLab API v4
- Bitbucket API v2

### AI Providers
- OpenAI API
- Anthropic Claude API
- HuggingFace Inference API
- Google AI Studio

### Мониторинг
- Prometheus для метрик
- Grafana для визуализации
- Sentry для ошибок
- Datadog для APM

## Безопасность

### Защита данных
- Шифрование данных в rest (AES-256)
- TLS 1.3 для всех соединений
- Хеширование паролей (bcrypt)
- JWT tokens с коротким временем жизни

### Валидация
- JSON Schema валидация всех входных данных
- Sanitization пользовательского ввода
- Rate limiting для предотвращения атак

### Аудит
- Логирование всех критических операций
- Трассировка запросов (request_id)
- Аудит изменений данных

## Производительность

### Кэширование
- Redis для сессий и кэша
- CDN для статических ресурсов
- Database connection pooling

### Оптимизация
- Индексы для частых запросов
- Materialized views для агрегаций
- Асинхронная обработка тяжелых операций

### Мониторинг
- Метрики latency, throughput, error rate
- Алертинг на аномалии
- Capacity planning на основе метрик

## Заключение

Эта схема данных и API спецификация обеспечивает:
1. **Масштабируемость**: Четкая структура для роста
2. **Безопасность**: Встроенные механизмы защиты
3. **Гибкость**: Поддержка различных use cases
4. **Надежность**: Отказоустойчивая архитектура
5. **Производительность**: Оптимизированные запросы и кэширование

Система спроектирована для обработки миллионов запросов в день while maintaining sub-second response times for critical operations.