# Repository Guidelines

## Forms
- Always build forms with `useAppForm` from `@montara-mail/shared/hooks` (TanStack Form) and its shared field/form components (`TextField`, `TextareaField`, `NumberField`, `PasswordField`, `SelectField`, `ComboboxField`, `SubmitButton`).
- Define form Zod validation schemas using plain string fields (`z.string().trim()`), converting numeric or structured values on submit.

## Frontend Architecture (`apps/web-ui`, `apps/admin-ui`)

### API Layering
Structure every API call strictly along `lib/api/services` → `lib/api/queries` → `components/`:
- `lib/api/dtos/` — Request Type and Response Type (plus Zod schemas) for each model/domain.
- `lib/api/models/` — Object data models mapped from the API.
- `lib/api/services/` — HTTP endpoint calls typed with `dtos` and `models`.
- `lib/api/queries/` — TanStack Query options and mutations consumed by hooks and components.

### Routes & Partial Components
- Keep route files (`src/routes/`) strictly for rendering the page / page content and configuring SEO/head metadata.
- Place state, side effects, and domain helpers in `hooks/` or `lib/`.
- Place all partial components inside `components/`, organized according to their corresponding page or feature domain.

## Feature & Wiring Workflow
- Before building a new feature or wiring a feature end-to-end, enter `/plan` mode first and ask the user about their expectations, edge cases, and acceptance criteria for the feature.
