export function groupByEvent<T extends { event: { id: string } }>(tickets: T[]): { event: T["event"]; tickets: T[] }[] {
  const groups = new Map<string, { event: T["event"]; tickets: T[] }>();
  for (const ticket of tickets) {
    const group = groups.get(ticket.event.id);
    if (group) {
      group.tickets.push(ticket);
    } else {
      groups.set(ticket.event.id, { event: ticket.event, tickets: [ticket] });
    }
  }
  return [...groups.values()];
}
