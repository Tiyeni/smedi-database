import React from 'react';
// @ts-ignore
import { Head, Link } from '@inertiajs/react';
import AuthLayout from '@/layouts/Auth';

interface ForbiddenProps {
  message?: string;
  resource?: string;
}

const Forbidden: React.FC<ForbiddenProps> = ({ message }) => {
  return (
    <AuthLayout>
      <Head title="Access denied" />
      <div className="py-8 px-4 sm:px-10 text-center space-y-4">
        <p className="text-sm font-semibold text-muted-foreground">403</p>
        <h1 className="text-2xl font-bold">Access denied</h1>
        <p className="text-muted-foreground">
          {message || "You don't have permission to access this page."}
        </p>
        <div className="flex items-center justify-center gap-4 pt-2">
          <button
            type="button"
            onClick={() => window.history.back()}
            className="text-sm font-medium underline underline-offset-4"
          >
            Go back
          </button>
          <Link href="/" className="text-sm font-medium underline underline-offset-4">
            Go to home
          </Link>
        </div>
      </div>
    </AuthLayout>
  );
};

export default Forbidden;
