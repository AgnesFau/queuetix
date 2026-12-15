"use client";

import { type AdminEvent, createCategory, deleteCategory, updateCategory } from "@/lib/admin-events";

import { CategoryForm } from "./category-form";

type Props = { event: AdminEvent; onChange: () => Promise<void> };

export function CategoryManager({ event, onChange }: Props) {
  const draft = event.status === "DRAFT";
  return (
    <section className="flex flex-col gap-2">
      <h2 className="text-lg font-medium">Kategori tiket</h2>
      {!draft && (
        <p className="text-sm text-zinc-600 dark:text-zinc-400">
          Setelah event terbit, harga tidak bisa diubah dan kategori baru tidak bisa ditambah.
        </p>
      )}
      <ul className="divide-y divide-zinc-200 border-y border-zinc-200 dark:divide-zinc-800 dark:border-zinc-800">
        {event.categories.map((category) => (
          <li key={`${category.id}-${category.name}-${category.price}-${category.quota}`}>
            <CategoryForm
              category={category}
              priceLocked={!draft}
              submitLabel="Simpan"
              onSave={async (payload) => {
                await updateCategory(category.id, payload);
                await onChange();
              }}
              onDelete={async () => {
                await deleteCategory(category.id);
                await onChange();
              }}
            />
          </li>
        ))}
        {draft && (
          <li>
            <CategoryForm
              submitLabel="Tambah kategori"
              onSave={async (payload) => {
                await createCategory(event.id, payload);
                await onChange();
              }}
            />
          </li>
        )}
      </ul>
    </section>
  );
}
