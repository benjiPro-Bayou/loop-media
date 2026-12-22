import { Header, SmallButton } from "../../../components/kit";
import { PeopleList } from "../../../components/PeopleList";
import { Screen } from "../../../components/ui";
import { seed, useEngagement } from "../../../lib/engagement";
import { usePeople } from "../../../lib/videos";
import { useEffect } from "react";

// Accounts the caller blocked (ADR 0062), opened from Privacy. Someone
// unblocked here stays in the list until it is left, to undo a slip.
export default function Blocked() {
  const eng = useEngagement();
  const people = usePeople("blocked");
  useEffect(() => people.items.forEach((u) => seed("block", u.id, true)), [people.items]);
  return (
    <Screen>
      <Header title="Blocked accounts" />
      <PeopleList
        list={people}
        icon="block"
        empty="No blocked accounts"
        detail="To block someone, open their profile and tap More."
        action={(u) => {
          const on = eng.has("block", u.id);
          return <SmallButton label={on ? "Unblock" : "Block"} a11yLabel={`${on ? "Unblock" : "Block"} @${u.handle}`} tone={on ? "surface" : "coral"} onPress={() => void eng.toggle("block", u.id)} />;
        }}
      />
    </Screen>
  );
}
