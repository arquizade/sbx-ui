import App from "../App";

// The whole dashboard lives in the existing App shell. Inertia owns the page
// lifecycle; the views fetch their own data from /api.
export default function Dashboard() {
  return <App />;
}
