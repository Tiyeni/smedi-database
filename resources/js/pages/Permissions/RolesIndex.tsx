import React from 'react';
import { Head } from '@inertiajs/react';
import { Role } from '@/types/permissions';
import { CrudPage } from '@/components/Crud/CrudPage';
import { renderStatsCards } from '@/lib/crud-page-utils';
import { 
  RoleCreateForm, 
  RoleEditForm, 
  RoleDetailView,
  roleColumns, 
  roleColumnsMobile, 
  roleFilters,
  roleQuickFilters,
  createRoleAdditionalActions
} from './sections';
import { 
  roleStatsConfigs, 
  roleSimpleFilters, 
  rolePageActions,
  roleActionHandlers
} from './sections/rolePageConfig';
import Admin from '@/layouts/Admin';

interface RoleListResponse {
  data: Role[];
  total: number;
  perPage: number;
  currentPage: number;
  lastPage: number;
  from?: number;
  to?: number;
}

interface RolesIndexProps {
  auth: any;
  data: RoleListResponse;
  filters: any;
  stats?: {
    total_roles: number;
    active_roles: number;
    inactive_roles: number;
    total_users_with_roles: number;
  };
  permissions?: {
    canCreate: boolean;
    canEdit: boolean;
    canDelete: boolean;
    canManage: boolean;
  };
}

export default function RolesIndex({ 
  data, 
  filters = {}, 
  stats,
  permissions = {
    canCreate: true,
    canEdit: true,
    canDelete: true,
    canManage: true,
  },
  allPermissions = [],
  services = [],
  actions = []
}: RolesIndexProps & {
  allPermissions?: any[];
  services?: any[];
  actions?: any[];
}) {
  const isMobile = false; // Could use useIsMobile hook if available
  
  const handleRefresh = () => {
    // Refresh logic handled by CrudPage
  };

  // Create additional actions (beyond the default View/Edit/Delete that CrudPage provides)
  // Activate/Deactivate, Duplicate and Assign Users are hidden until their API routes / page
  // exist. Role status can be changed from the edit form.
  const additionalActions = createRoleAdditionalActions({
    onManagePermissions: permissions.canManage ? roleActionHandlers.handleManagePermissions : undefined,
  });

  // For now, just use the forms directly without wrapping
  // CrudPage will pass all required props

  // Configure filters and actions
  const simpleFilters = roleSimpleFilters(stats);
  const pageActions = rolePageActions(permissions);

  return (
    <Admin title="Role Management">
      <Head title="Roles - Management" />
      
      <div className="flex flex-col gap-4 py-4 md:gap-6 md:py-6">
        {/* Statistics Cards */}
        {renderStatsCards(stats, roleStatsConfigs)}

        {/* Main CRUD Component */}
        <div className="px-0">
          <CrudPage<Role>
          data={data}
          filters={filters}
          title="My Roles"
          resourceName="roles"
          route="/admin/permissions"
          columns={isMobile ? roleColumnsMobile : roleColumns}
          actions={additionalActions}
          simpleFilters={simpleFilters}
          pageActions={pageActions}
          createForm={RoleCreateForm}
          editForm={RoleEditForm}
          detailView={RoleDetailView}
          onRefresh={handleRefresh}
        />
        </div>
      </div>
    </Admin>
  );
}