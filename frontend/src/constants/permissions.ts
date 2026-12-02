export const PERMISSIONS = {
  SYSTEM: {
    MENU: {
      ADD: 'system:menu:add',
      EDIT: 'system:menu:edit',
      DELETE: 'system:menu:delete',
    },
    ROLE: {
      ADD: 'system:role:add',
      EDIT: 'system:role:edit',
      DELETE: 'system:role:delete',
    },
    USER: {
      ADD: 'system:user:add',
      EDIT: 'system:user:edit',
      DELETE: 'system:user:delete',
      INVITE: 'system:user:invite',
    },
    LOGIN_LOG: {
      CLEAN: 'system:login_log:clean',
    },
  },
} as const
